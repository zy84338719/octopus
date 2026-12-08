package infra

// lifecycle.go —— lifecycle.Manager → lifecycle.App 适配。
//
// transport 层（oekit/kitex RunServer 等）要的是 lifecycle.App（AddResource/
// GoBackground/Context/RequestShutdown），octopus 的停机编排用的是 core/lifecycle.Manager
// （逐阶段超时预算 + panic 隔离，见 main.go 停机编排注释）。本适配让两者对接：
// Manager 语义保留，App 缺超时参数的 AddResource 走 defaultStageTimeout。
//
// 不整体迁 oekit/bootstrap.App 的原因：其 AddResource 无逐阶段超时，
// 会退化「outbox 排空吃光后续预算」的隔离语义。

import (
	"context"
	"time"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/core/lifecycle"
	"github.com/oekit/logx"
)

var lifecycleLog = logx.NewSlogLogger("octopus-lifecycle")

// defaultStageTimeout App 侧注册资源缺省的单阶段关闭超时
const defaultStageTimeout = 20 * time.Second

type lifecycleApp struct {
	mgr             *lifecycle.Manager
	ctx             context.Context
	requestShutdown func()
	resourceTimeout time.Duration
}

// AdaptLifecycle 把 Manager 适配为 transport 层所需的 lifecycle.App。
// requestShutdown 在 transport 启动失败（RunServer 的 panic/探活占用路径）时被调，
// 应触发宿主整体停机。resourceTimeout 是 AddResource 注册资源的单阶段关闭预算
// （<=0 取 defaultStageTimeout）——hertz/kitex RunServer 注册的 server Shutdown
// 预算需与 server.WithExitWaitTime 同量级（hertz 内部以 ExitWaitTime 再截断，
// 取 min），否则配置里的排空上限会被阶段预算悄悄腰斩。
func AdaptLifecycle(mgr *lifecycle.Manager, requestShutdown func(), resourceTimeout time.Duration) lifecycle.App {
	if resourceTimeout <= 0 {
		resourceTimeout = defaultStageTimeout
	}
	return &lifecycleApp{
		mgr:             mgr,
		ctx:             context.Background(),
		requestShutdown: requestShutdown,
		resourceTimeout: resourceTimeout,
	}
}

func (a *lifecycleApp) Context() context.Context { return a.ctx }

func (a *lifecycleApp) AddResource(name string, closer func(context.Context) error) {
	a.mgr.Add(name, closer, a.resourceTimeout)
}

// AddResourceTimeout 实现 core/lifecycle.ResourceAdderWithTimeout 可选能力
// （core v0.18.0 #227）：transport 层经 lifecycle.AddResourceWithTimeout 注册
// 时逐资源预算不被回退吞掉（RunServer 当前仍走 AddResource——那条路径用本
// 适配层构造时注入的 resourceTimeout 统一预算）。
func (a *lifecycleApp) AddResourceTimeout(name string, timeout time.Duration, closer func(context.Context) error) {
	a.mgr.AddResourceTimeout(name, timeout, closer)
}

func (a *lifecycleApp) GoBackground(name string, fn func(ctx context.Context)) {
	// async.Runner：panic 恢复 + 栈捕获统一走 oekit async（禁裸 go func），
	// 实例 handler 保留本层职责——后台任务 panic 即请求宿主整体停机。
	// v0.26 起 PanicHandler 签名带 ctx + r any（错误上报同口过）
	runner := async.Runner{Handler: func(_ context.Context, msg any, stack []byte) {
		lifecycleLog.Errorf("background panicked: %v\n%s", msg, stack)
		a.RequestShutdown()
	}}
	runner.GoSafeLabeled(name, func() { fn(a.ctx) })
}

func (a *lifecycleApp) RequestShutdown() {
	if a.requestShutdown != nil {
		a.requestShutdown()
	}
}
