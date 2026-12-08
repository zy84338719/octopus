package botrun

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type testSpec struct {
	ID    uint
	Token string
}

func newTestRunner(load func(ctx context.Context) ([]testSpec, error), started, stopped *atomic.Int32) *Runner[testSpec] {
	return &Runner[testSpec]{
		Name:  "test",
		IDOf:  func(sp testSpec) uint { return sp.ID },
		Valid: func(sp testSpec) bool { return sp.Token != "" },
		Load:  load,
		Start: func(ctx context.Context, sp testSpec) {
			started.Add(1)
			<-ctx.Done() // 阻塞至取消，模拟长循环
		},
		Stop: func(channelID uint) { stopped.Add(1) },
	}
}

func waitLoops(t *testing.T, r *Runner[testSpec], n int) {
	t.Helper()
	waitCond(t, func() bool { return len(r.Running()) == n }, "loops converged")
}

func TestReconcileAddRemove(t *testing.T) {
	var started, stopped atomic.Int32
	specs := []testSpec{{ID: 1, Token: "a"}, {ID: 2, Token: "b"}, {ID: 3}} // 3 无 token 被 Valid 过滤
	r := newTestRunner(func(ctx context.Context) ([]testSpec, error) { return specs, nil }, &started, &stopped)

	r.Reconcile(context.Background())
	waitCond(t, func() bool { return started.Load() == 2 && len(r.Running()) == 2 }, "initial start")

	// 幂等：再跑一轮不新增
	r.Reconcile(context.Background())
	waitCond(t, func() bool { return started.Load() == 2 && len(r.Running()) == 2 }, "idempotent reconcile")
	if started.Load() != 2 {
		t.Fatalf("idempotent reconcile started=%d, want 2", started.Load())
	}

	// 移除 1 号
	specs = specs[1:]
	r.Reconcile(context.Background())
	waitCond(t, func() bool { return stopped.Load() == 1 && len(r.Running()) == 1 }, "remove loop")
	if stopped.Load() != 1 {
		t.Fatalf("stopped=%d, want 1", stopped.Load())
	}
}

func TestReconcileRestartOnSpecChange(t *testing.T) {
	var started, stopped atomic.Int32
	specs := []testSpec{{ID: 1, Token: "a"}}
	r := newTestRunner(func(ctx context.Context) ([]testSpec, error) { return specs, nil }, &started, &stopped)

	r.Reconcile(context.Background())
	waitCond(t, func() bool { return started.Load() == 1 }, "first start")

	// 同 ID 换 token：应停止旧循环并重启（spec 进键，换规格即换键）
	specs = []testSpec{{ID: 1, Token: "b"}}
	r.Reconcile(context.Background())
	waitCond(t, func() bool { return started.Load() == 2 && stopped.Load() == 1 }, "restart on spec change")
}

func waitCond(t *testing.T, cond func() bool, what string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met: %s", what)
}

func TestReconcileLoadFailureKeepsRunning(t *testing.T) {
	var started, stopped atomic.Int32
	fail := false
	r := newTestRunner(func(ctx context.Context) ([]testSpec, error) {
		if fail {
			return nil, context.DeadlineExceeded
		}
		return []testSpec{{ID: 1, Token: "a"}}, nil
	}, &started, &stopped)

	r.Reconcile(context.Background())
	waitLoops(t, r, 1)

	fail = true
	r.Reconcile(context.Background())
	if got := len(r.Running()); got != 1 {
		t.Fatalf("load failure should keep loops running, got %d", got)
	}
	if stopped.Load() != 0 {
		t.Fatalf("load failure should not stop loops, stopped=%d", stopped.Load())
	}
}

func TestStopAll(t *testing.T) {
	var started, stopped atomic.Int32
	r := newTestRunner(func(ctx context.Context) ([]testSpec, error) {
		return []testSpec{{ID: 1, Token: "a"}, {ID: 2, Token: "b"}}, nil
	}, &started, &stopped)
	r.Reconcile(context.Background())
	// 先等两条循环**真正进入 fn**（started==2）再停机：slot 注册与 fn 首跑是异步的，
	// cancel 抢在首跑前 = 「已取消的 ctx 不首跑」（库契约），fn 内的 Stop 钩子不触发
	// ——没启动过的循环没有连接可清理，属正确语义
	waitCond(t, func() bool { return started.Load() == 2 }, "both loops running")

	r.StopAll()
	waitCond(t, func() bool { return stopped.Load() == 2 }, "StopAll fired Stop hooks")
}

// TestRestartOnLoopExit Start 提前返回（无 ctx 取消=意外死亡）时，Supervise 必须按
// 退避自动重启——旧手搓版要等下一轮 Reconcile 的 done 探活才发现僵尸条目。
func TestRestartOnLoopExit(t *testing.T) {
	var started atomic.Int32
	specs := []testSpec{{ID: 1, Token: "a"}}
	r := &Runner[testSpec]{
		Name: "test",
		IDOf: func(sp testSpec) uint { return sp.ID },
		Load: func(ctx context.Context) ([]testSpec, error) { return specs, nil },
		Start: func(ctx context.Context, sp testSpec) {
			started.Add(1) // 立即返回：模拟循环崩溃退出（无 ctx 取消）
		},
	}

	r.Reconcile(context.Background())
	// 库侧 Supervise 退避重启：首跑退出 → 重启（默认立即档）。等重启计数到位即可
	waitCond(t, func() bool { return started.Load() >= 2 }, "supervised restart after exit")
}
