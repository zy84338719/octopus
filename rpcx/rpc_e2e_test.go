package rpcx_test

// Kitex 客户端 ↔ 服务端真实回环测试：进程内起 octopus RPC server（生成契约 + rpchandler），
// 经 rpcx.NewClientAddr 直连 / rpcx.NewClient 走 NNS 发现，钉住 Ping / TriggerTaskByToken
// 的契约、错误映射与服务发现通路。这是「服务间调用走 Kitex + oekit NNS」原则的可执行验证
// （端口层面的连通性冒烟见 script/rpcsmoke）。

import (
	"context"
	stderrors "errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/kitex/pkg/transmeta"
	kitexserver "github.com/cloudwego/kitex/server"
	"github.com/glebarez/sqlite"
	"github.com/oekit/nns"
	nnsnacos "github.com/oekit/nns/nacos"
	"github.com/oekit/registry"
	"github.com/oekit/registry/nacos"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/internal/rpchandler"
	octopusrpc "github.com/zy84338719/octopus/kitex_gen/octopusrpc"
	octopusrpcservice "github.com/zy84338719/octopus/kitex_gen/octopusrpc/octopusrpcservice"
	"github.com/zy84338719/octopus/pkg"
	"github.com/zy84338719/octopus/rpcx"
)

// setupRepoFixture 临时 sqlite 仓储（TriggerTaskByToken 走 service 层需要 TaskTimer 仓）
func setupRepoFixture(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
		repository.Default = nil
	})
	if err := repomysql.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	repomysql.SetDB(db)
	repository.Default = &repository.RepoContainer{
		Channel:     repomysql.NewChannelRepo(),
		MsgTemplate: repomysql.NewMsgTemplateRepo(),
		TaskTimer:   repomysql.NewTaskTimerRepo(),
		SendLog:     repomysql.NewSendLogRepo(),
		BotType:     repomysql.NewBotTypeRepo(),
		AuditLog:    repomysql.NewAuditLogRepo(),
		AlertTicket: repomysql.NewAlertTicketRepo(),
		AgentSess:   repomysql.NewAgentSessionRepo(),
		Inbox:       repomysql.NewInboxRepo(),
		Subscriber:  repomysql.NewSubscriberRepo(),
		ApiKey:      repomysql.NewApiKeyRepo(),
	}
}

func startRPCServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	svr := octopusrpcservice.NewServer(rpchandler.New(),
		kitexserver.WithServiceAddr(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: mustPort(addr)}),
		kitexserver.WithMetaHandler(transmeta.ServerTTHeaderHandler),
	)
	go func() {
		_ = svr.Run()
	}()
	t.Cleanup(func() { _ = svr.Stop() })

	// 等监听就绪
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return addr
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("rpc server 未就绪: %s", addr)
	return ""
}

func mustPort(addr string) int {
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	var p int
	for _, c := range portStr {
		p = p*10 + int(c-'0')
	}
	return p
}

func TestRPCRoundTrip_PingAndTrigger(t *testing.T) {
	setupRepoFixture(t)
	addr := startRPCServer(t)
	cli, err := rpcx.NewClientAddr(addr)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Ping 回环
	ping, err := cli.Ping(ctx)
	if err != nil || ping == nil || !ping.Ok {
		t.Fatalf("Ping 回环失败: %v, %v", ping, err)
	}

	// 假 token 触发：service 层 ErrNotFound → BizStatusError → TTHeader biz-status
	// 经 WithBizErrorBridge 收敛为 pkg BizError（404）沿 error 通道上抛
	_, err = cli.TriggerTaskByToken(ctx, &octopusrpc.TriggerTaskReq{TriggerToken: "e2e-bogus"})
	if err == nil {
		t.Fatal("假 token 应报错")
	}
	var biz *pkg.AppError
	if !stderrors.As(err, &biz) {
		t.Fatalf("应收到 BizError（bridge 收敛），got %T: %v", err, err)
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("应收到 not found 业务错误，got: %v", err)
	}
	t.Logf("TriggerTaskByToken 错误通路: %v", err)
}

// TestRPCNNSDiscovery 经 NNS 服务发现的回环：mock 模式 + 静态实例注册 rpcx.ServiceName，
// 客户端 NewClient 走 nnskitex 解析——钉住「S2S 调用按服务名发现」主路径。
// 静态实例须显式给权重：kitex 加权负载均衡会丢弃 weight<=0 的实例（Nacos 语义里
// 零权重即 drain，不做回填），registry.Instance 零值必须在构造点显式补默认 10。
func TestRPCNNSDiscovery(t *testing.T) {
	setupRepoFixture(t)
	addr := startRPCServer(t)
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port := 0
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}

	// mock 模式不连 Nacos；静态实例指向进程内回环 server。
	// nns v0.12.0 起 Nacos 焊死构造迁入 nns/nacos（nnsnacos.New）。
	nnsc := nnsnacos.New(nacos.Bootstrap{},
		nns.WithMockMode(true),
		nns.WithStaticInstance(rpcx.ServiceName, []registry.Instance{{IP: "127.0.0.1", Port: port, Weight: 10}}),
	)
	t.Cleanup(func() { _ = nnsc.Close(context.Background()) })

	cli, err := rpcx.NewClient(nnsc.ServiceClient())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ping, err := cli.Ping(ctx)
	if err != nil || ping == nil || !ping.Ok {
		t.Fatalf("NNS 发现 Ping 失败: %v, %v", ping, err)
	}
	_, err = cli.TriggerTaskByToken(ctx, &octopusrpc.TriggerTaskReq{TriggerToken: "e2e-bogus"})
	var biz *pkg.AppError
	if !stderrors.As(err, &biz) {
		t.Fatalf("NNS 发现路径应收到 BizError，got %T: %v", err, err)
	}
}
