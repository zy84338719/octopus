package main

import (
	"context"
	"flag"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/core/lifecycle"
	"github.com/oekit/core/version"
	ekithertz "github.com/oekit/hertz"
	ekitkitex "github.com/oekit/kitex"
	kitexotel "github.com/oekit/kitex/observability/tracing/instrumentation/kitexotel"
	"github.com/oekit/logx"
	"github.com/oekit/logx/kitexlog"
	"github.com/oekit/metrics"
	mw "github.com/oekit/middleware"
	"github.com/oekit/nns"
	nnsnacos "github.com/oekit/nns/nacos"
	"github.com/oekit/registry"
	"github.com/oekit/registry/sdbridge"
	"github.com/oekit/tracing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	kitexklog "github.com/cloudwego/kitex/pkg/klog"
	"github.com/cloudwego/kitex/pkg/transmeta"
	kitexserver "github.com/cloudwego/kitex/server"
	"github.com/hertz-contrib/cors"
	hertzlogrus "github.com/hertz-contrib/obs-opentelemetry/logging/logrus"
	hertztracing "github.com/hertz-contrib/obs-opentelemetry/tracing"

	"github.com/zy84338719/octopus/internal/config"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/middleware"
	"github.com/zy84338719/octopus/internal/nnsutil"
	"github.com/zy84338719/octopus/internal/rpchandler"
	"github.com/zy84338719/octopus/internal/svc"
	octopusrpcservice "github.com/zy84338719/octopus/kitex_gen/octopusrpc/octopusrpcservice"
	"github.com/zy84338719/octopus/rpcx"
)

var log = logx.NewSlogLogger("octopus")

func main() {
	// oekit async.GoSafe 的 panic 恢复日志接 logx（bot 回复/停机监听等后台 goroutine 兜底）；
	// v0.26 起签名带 ctx + r any（错误上报同口过，ctx 携带任务标签）
	async.SetPanicHandler(func(ctx context.Context, msg any, stack []byte) {
		log.Errorf("goroutine panic recovered: %v %s", msg, string(stack))
	})

	ctx := context.Background()
	env := flag.String("env", "local", "runtime environment (dev/prod)")
	flag.Parse()

	cfg := config.LoadConfig(*env)

	metrics.Init("octopus")

	svcCtx := svc.InitServiceContext(cfg)

	var nnsOpts []nns.NNSOption
	if cfg.NNS.MockMode {
		nnsOpts = append(nnsOpts, nns.WithMockMode(true))
	}
	for svcName, svcCfg := range cfg.NNS.Services {
		instances := make([]registry.Instance, len(svcCfg.StaticInstances))
		for i, inst := range svcCfg.StaticInstances {
			// Weight 留零值：nns 静态实例入口对 Weight<=0 回填默认权重 10
			// （oekit/nns#61 修复，与 registry.Apply/InfoFrom 同口径），
			// 无需在配置转换处手补。
			instances[i] = registry.Instance{IP: inst.IP, Port: int(inst.Port)}
		}
		nnsOpts = append(nnsOpts, nns.WithStaticInstance(svcName, instances))
	}
	// nns.New 的 Nacos 焊死构造自 nns v0.12.0 迁入嵌套模块 nns/nacos
	// （nnsnacos.New，签名与行为逐字迁移；根包仅保留发现/注册能力）。
	nnsc := nnsnacos.New(cfg.Nacos, nnsOpts...)
	if cfg.NNS.Enabled {
		depServices := make([]string, 0, len(cfg.NNS.Services))
		for svcName := range cfg.NNS.Services {
			depServices = append(depServices, svcName)
		}
		if err := nnsc.Init(ctx, "octopus", depServices); err != nil {
			log.Warnf("[nns] init failed: %v", err)
		}
	}
	nnsutil.NNSClient = nnsc

	var otelShutdown func(ctx context.Context) error
	if cfg.Otel.Enabled {
		provider, err := tracing.Init(tracing.Config{
			ServiceName: "octopus",
			Endpoint:    cfg.Otel.ExportEndpoint,
			Insecure:    cfg.Otel.Insecure,
		})
		if err != nil {
			log.Warnf("[otel] tracing init failed: %v", err)
		} else {
			otelShutdown = provider.Shutdown
		}
	}

	logger := hertzlogrus.NewLogger()
	hlog.SetLogger(logger)
	hlog.SetLevel(hlog.LevelInfo)

	tracer, tracingCfg := hertztracing.NewServerTracer()

	// JoinHostPort：IPv6 字面量补括号（Sprintf 拼 :: 会产出三段坏地址）
	addr := net.JoinHostPort(svcCtx.Config.Host, strconv.Itoa(svcCtx.Config.Port))
	// HTTP 层加固：显式超时（收紧 Hertz 内置 3 分钟默认）+ 请求体上限，
	// 均可经 YAML server 节覆盖（Nacos 热更对 server options 不生效，需重启）
	// ExitWaitTimeout：HTTP 连接排空上限（h.Shutdown 内部以 ExitWaitTime 截断），
	// 同时作为 RunServer 注册资源（h.Shutdown/svr.Stop）的单阶段预算——teardown
	// 其余阶段在排空之后独立计预算，不再被本值腰斩（旧版 teardown 住在 OnShutdown
	// 钩子链里时才需放大本值兜底）
	h := server.Default(server.WithHostPorts(addr), tracer,
		server.WithReadTimeout(cfg.Server.GetReadTimeout()),
		server.WithWriteTimeout(cfg.Server.GetWriteTimeout()),
		server.WithIdleTimeout(cfg.Server.GetIdleTimeout()),
		server.WithMaxRequestBodySize(cfg.Server.GetMaxRequestBodyBytes()),
		server.WithExitWaitTime(cfg.Server.GetExitWaitTimeout()),
	)

	// 注册全局中间件（CORS → Prometheus → TraceID → Recovery → Response → AccessLog → OTel tracing）
	// middleware v0.10/v0.11 起 StackConfig 一键透传：Prometheus 保证挂栈首、
	// AccessLogOptions 透传凭证路径脱敏——webhook/alert、task/trigger 的 token
	// 是 URL 凭证，落日志前按前缀打码（middleware#12 采纳）
	// 鉴权由 zeus 网关统一处理，octopus 从 X-Auth-* 头读取身份（见 middleware/zeus.go）
	h.Use(cors.Default())
	stack := mw.DefaultMiddleware(mw.StackConfig{
		SkipPaths: []string{"/metrics", "/ping", "/health", "/buildVersion"},
		Prometheus: &mw.PrometheusConfig{
			ServiceName: "octopus",
			Namespace:   "octopus",
			Registry:    metrics.Registry,
		},
		AccessLogOptions: []mw.AccessLogOption{
			mw.WithAccessLogRedactPathPrefixes("/api/v2/webhook/alert/", "/api/v2/task/trigger/"),
		},
	})
	for _, m := range stack {
		h.Use(m)
	}
	h.Use(hertztracing.ServerMiddleware(tracingCfg))

	// 网关信任头立证（middleware smartauth #169，opt-in，默认关闭=存量行为）：
	// 开启后呈现立证（X-Auth-User-ID/Signature 在场）的请求必须过 HMAC 签名
	// 或内网来源验证，验不过 401+剥头——直连伪造 X-Auth-* 的冒充面关闭；
	// 未呈现（免认证路径/网关未注入）照旧落下方身份链的 AnonymousClaims。
	// CIDR 文法非法启动即失败（与 outbound.allow_cidrs 同口径）。
	if cfg.Zeus.GatewayTrust.Enabled {
		trust, err := middleware.BuildGatewayTrust(cfg.Zeus.GatewayTrust)
		if err != nil {
			log.Errorf("[gateway] invalid gateway_trust config: %v", err)
			os.Exit(1)
		}
		h.Use(middleware.GatewayTrustVerify(trust))
		log.Infof("[gateway] trust verification enabled (loopback_trusted=%v, sources=%d)",
			cfg.Zeus.GatewayTrust.TrustLoopback == nil || *cfg.Zeus.GatewayTrust.TrustLoopback,
			len(cfg.Zeus.GatewayTrust.TrustedSources))
	}

	// 身份链（middleware#98/#136 收编）：网关注入的 X-Auth-* 头入口一次解析进
	// claims，handler 侧 GetUserId/GetRole 零重复解析（此前 16 处逐 handler 读头
	// + 每请求重复解析角色 + 宽容数字提取的畸变面退役）。免认证路径（webhook/
	// task trigger/探活）网关不注入头 → Missing=AnonymousClaims 显式匿名；
	// 超管角色启动期定版（热更不生效，全请求口径一致）；脏角色头默认拒载。
	h.Use(mw.TrustedHeadersIdentity(mw.TrustedIdentityConfig{
		AdminRoles: middleware.ParseAdminRoles(cfg.Zeus.AdminRoleIDs),
		Missing:    mw.AnonymousClaims,
	}))

	register(h)

	// 停机编排（oekit core/lifecycle.Manager，原 logx/shutdown 已归位 lifecycle）：
	// 各阶段独立超时预算——outbox 排空一旦卡住不会吃光后续阶段的预算；
	// Manager 同时隔离单阶段 panic，不再中断剩余清理。core v0.20.0 起支持
	// AddInPhase 相位编排（#265），本进程的关停序因此显式声明为：
	// nns 反注册（PhaseDefault，先于一切阶段任务）→ HTTP 排空 → RPC 停止
	// （transport 注册为 PhaseDefault，跟随反注册之后）→ svc 后台收尾
	// （PhaseClose）→ otel flush（PhaseWait）→ nns client 关闭（PhaseFinal）。
	// 注意 PhaseDefault 数值序在最前，反注册不能放进 PhasePreClose——否则会排到
	// 停监听之后，重现「端口已死、注册中心还在」的幽灵实例窗口。
	teardown := lifecycle.New(30 * time.Second)

	// 停机入口收敛一处（信号 / transport 启动失败 RequestShutdown 双路）：
	// once 防双路重入；teardown 的 job 序里含 h.Shutdown，故 OnShutdown 不再
	// 反向驱动 teardown（sync.Once 重入即死锁）。
	shutdownDone := make(chan struct{})
	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			log.Infof("shutting down...")
			teardown.Shutdown(context.Background())
			// 各阶段失败（含 panic 隔离出的错误）事后汇总，停机链路异常不再只散落在各阶段日志里
			for _, err := range teardown.Errors() {
				log.Errorf("shutdown stage failed: %v", err)
			}
			close(shutdownDone)
		})
	}
	lcApp := infra.AdaptLifecycle(teardown, func() {
		// transport 启动失败（RunServer 的 panic/端口被占/探活超时）：触发宿主整体停机
		async.GoSafe(shutdown)
	}, cfg.Server.GetExitWaitTimeout())

	// nns 反注册必须先于停监听（先摘流量）：否则「端口已死、注册中心还在」的
	// 窗口内 RPC 消费方（rpcx.NewClient 发现）持续拨到死端点。只摘注册不关 client
	//——内容源（nnsutil.CallHTTP）与收尾轮 worker 还要用发现能力，Close 收在最后。
	// 每次调用独立预算（nnsBudget）：共享 10s 阶段预算下，一次挂起的注销会饿死
	// 第二个名字的注销（幽灵实例残留）。
	teardown.Add("nns-deregister", func(ctx context.Context) error {
		d1, c1 := nnsBudget(ctx)
		defer c1()
		_ = nnsc.DeregisterAs(d1, rpcx.ServiceName, cfg.Rpc.GetPort())
		d2, c2 := nnsBudget(ctx)
		defer c2()
		_ = nnsc.Deregister(d2, cfg.Port)
		return nil
	}, 10*time.Second)

	// 自注册（HTTP 短名 + RPC 分名，NNS Instance 单端口模型各占一个服务名）：
	// mock/未启用时库侧为幂等 no-op success（nns v0.5.9 #66），无需门控——真故障
	//（Nacos 连不上）仍走 error 路径打 Warn。注册与注销无条件对称调用。
	// 两侧注册都延迟到各自 WithOnReady（listener 就绪后才回调）：消除「注册中心
	// 已有实例但端口未监听」窗口，启动失败不回调 = 不注册死实例；单次（反）注册
	// 预算见 nnsBudget。消费方：HTTP 短名 nnsutil.CallHTTP，RPC 名 rpcx.NewClient。
	log.Infof("Starting octopus server at %s (env=%s)", addr, *env)
	ekithertz.RunServer(lcApp, "octopus-http", h, ekithertz.WithOnReady(func(ctx context.Context) {
		regCtx, cancel := nnsBudget(ctx)
		defer cancel()
		if err := nnsc.Register(regCtx, cfg.Port, registry.WithMetadata(version.Metadata())); err != nil {
			log.Warnf("[nns] register service failed: %v", err)
		}
	}))

	// 对内 RPC（Kitex/Thrift，契约 idl/octopus_rpc.thrift）：服务间调用一律走本端口；
	// 外部（浏览器/集成方/webhook）仍走 hz HTTP。端口约定：k8s RPC 9090 / HTTP 8080，
	// 本地调试独立端口（octopus：RPC 19016 / HTTP 19015），YAML `rpc.port` 可覆盖。
	kitexklog.SetLogger(kitexlog.NewLogger(logx.NewSlogLogger("octopus-kitex")))
	rpcOpts := []kitexserver.Option{
		kitexserver.WithServiceAddr(&net.TCPAddr{IP: net.ParseIP("0.0.0.0"), Port: cfg.Rpc.GetPort()}),
		// 业务错误桥服务端对称项（oekit kitex）：注册 TTHeader meta handler，把 handler
		// 抛的类型化 BizStatusError 写进 biz-status 头——缺注册则业务错误被静默吞成
		// 假成功（rpcx/bizerr_transport_test.go 钉住该语义）。WithBizErrorMapper 把
		// AppError→BizStatusError 挂中间件出口单点生效（kitex#122）：逐 return 点的
		// toRPCError 人工纪律退役，漏映射路径的契约漂移由库侧杜绝。
		ekitkitex.WithBizErrorBridgeServer(
			ekitkitex.WithBizErrorMapper(rpchandler.BizErrorMapper),
		),
		// OTel 链路（oekit kitexotel）：metainfo 接收 + server span（消费方注入的
		// traceparent 经 metainfo 恢复）。MetaHandlers append 语义，与 TTHeader 并存；
		// 未开 OTel 时全局 tracer 为 noop，零开销。
		kitexserver.WithMetaHandler(transmeta.MetainfoServerHandler),
	}
	rpcOpts = append(rpcOpts, kitexotel.NewTracingServerOptions()...)
	rpcSvr := octopusrpcservice.NewServer(rpchandler.New(), rpcOpts...)
	// RPC 分名注册延迟到 WithOnReady（kitex v0.8.6 #290 Started 门，见上方自注册注释）。
	ekitkitex.RunServer(lcApp, "octopus-rpc", rpcSvr, ekitkitex.WithOnReady(func(ctx context.Context) {
		regCtx, cancel := nnsBudget(ctx)
		defer cancel()
		if err := nnsc.RegisterAs(regCtx, rpcx.ServiceName, cfg.Rpc.GetPort(), registry.WithMetadata(version.Metadata())); err != nil {
			log.Warnf("[nns] register rpc endpoint failed: %v", err)
		}
	}))

	teardown.AddInPhase(lifecycle.PhaseClose, "octopus-svc", func(ctx context.Context) error {
		// 停后台投递/巡检（等待进行中的一轮收尾；nns 反注册已在最前完成，
		// nnsc.Close 收在最后——收尾轮的内容源仍可走发现）
		svcCtx.Shutdown(ctx)
		return nil
	}, 20*time.Second)
	if otelShutdown != nil {
		teardown.AddInPhase(lifecycle.PhaseWait, "otel", otelShutdown, 10*time.Second)
	}
	// nns client 关闭收尾（摘流量已在最前的 nns-deregister 阶段完成，与注册
	// 无条件对称：mock/未启用时反注册为幂等 no-op success，nns v0.5.9 #66）。
	teardown.AddInPhase(lifecycle.PhaseFinal, "nns-close", func(ctx context.Context) error {
		// nns v0.11.0 起 Close 双入口归一为 Close(ctx) error（#279）：
		// 幂等 + 内部 5s 封顶不变，错误上抛给停机编排汇总。
		return nnsc.Close(ctx)
	}, 10*time.Second)

	// 信号处理归本编排独占（Spin 已退役——外部再 Listen 同一信号与 Spin 的
	// waitSignal 会竞争 CAS、主进程提前退出杀死钩子链的坑不复存在）：信号集对齐
	// Hertz Spin 口径（SIGINT/SIGTERM，SIGHUP 未被忽略时含之）；transport 启动
	// 失败经 RequestShutdown → shutdownDone 路径退出。
	signals := make(chan os.Signal, 1)
	sigSet := []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}
	if signal.Ignored(syscall.SIGHUP) {
		sigSet = []os.Signal{os.Interrupt, syscall.SIGTERM}
	}
	signal.Notify(signals, sigSet...)
	select {
	case sig := <-signals:
		log.Infof("received signal: %s", sig)
		shutdown()
	case <-shutdownDone:
		// 启动失败/程序化停机：teardown 已收敛
	}
}

// nnsBudget 单次（反）注册预算：registry/sdbridge.DefaultRegisterBudget 口径
// （kitex#191/#212，hertz #317 孪生）——注册中心不可达时最多阻塞 3s，不无界
// 拖住启动与优雅关停。
func nnsBudget(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, sdbridge.DefaultRegisterBudget)
}
