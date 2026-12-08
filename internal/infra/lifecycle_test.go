package infra

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oekit/core/lifecycle"
)

func TestAdaptLifecycle_RegistersResourcesAndRequestsShutdown(t *testing.T) {
	mgr := lifecycle.New(5 * time.Second)
	var shutdowns atomic.Int32
	app := AdaptLifecycle(mgr, func() { shutdowns.Add(1) }, 0) // 0 = defaultStageTimeout

	// AddResource → Manager 注册（close 阶段执行）
	var closed atomic.Bool
	app.AddResource("res", func(context.Context) error {
		closed.Store(true)
		return nil
	})

	// GoBackground 的 fn 收到可取消的 ctx
	done := make(chan struct{})
	app.GoBackground("bg", func(ctx context.Context) {
		defer close(done)
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	})

	if app.Context() == nil {
		t.Fatal("Context 不应为 nil")
	}
	// 可选能力面：ResourceAdderWithTimeout（core v0.18.0 #227）——transport 层
	// AddResourceWithTimeout type-assert 到本适配层时走逐资源预算路径
	if _, ok := app.(lifecycle.ResourceAdderWithTimeout); !ok {
		t.Fatal("应实现 ResourceAdderWithTimeout 可选能力")
	}
	app.RequestShutdown()
	if shutdowns.Load() != 1 {
		t.Fatal("RequestShutdown 应回调宿主停机")
	}

	mgr.Shutdown(context.Background())
	if !closed.Load() {
		t.Fatal("Manager 停机应执行 AddResource 注册的 closer")
	}
}
