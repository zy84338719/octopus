// Package botrun 双向机器人通道收消息循环的通用巡检骨架。
//
// 四个 bot manager（wecombot/feishubot/telegram/weixinclaw）的 Reconcile 逻辑同构：
// 加载目标规格 → 与运行中集合 diff（消失的停、新增的起）→ 记日志。
// 生命周期管理已收编 supervisor.Group（concurrency#143 落地，v0.31.0）——
// 起停/spec 变更重启/意外死亡退避重启/锁序/排水全部下沉库侧，本包只剩
// Load/Valid 过滤 + 日志 + Stop 清理钩子的 octopus 语义胶水。
package botrun

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oekit/concurrency/async/supervisor"
	"github.com/oekit/logx"
)

// Runner 某类通道的收消息循环巡检器（幂等，可周期调用 Reconcile）。
// T 为通道规格，必须可比较（字段均为可比较类型即可）。
type Runner[T comparable] struct {
	// Name 日志前缀（如 wecombot）
	Name string
	// IDOf 取规格的通道 ID
	IDOf func(T) uint
	// Valid 规格是否可运行（凭证不完整等返回 false 跳过）；nil 时全部有效
	Valid func(T) bool
	// Load 拉取当前应当运行的规格集合；nil 时 Reconcile 空跑
	Load func(ctx context.Context) ([]T, error)
	// Start 启动一个通道的收消息循环（通常阻塞至 ctx 取消）；在监督 goroutine 中调用。
	// 退出形态由库判读：ctx 取消=优雅结束；无取消的提前返回=意外死亡，按退避自动重启
	//（旧手搓版要等下一轮 Reconcile 的 done 探活才发现，重启延迟最长一个巡检周期）
	Start func(ctx context.Context, spec T)
	// Stop 通道循环停止后的清理（关连接/删游标），可为 nil；幂等
	Stop func(channelID uint)

	mu    sync.Mutex
	group *supervisor.Group[specView[T]]
}

// specView 库侧目标：key 编码「身份+规格」（supervisor 契约——spec 变化即换键，
// 旧循环停、新循环起）；chanID 单独携带供 Stop 清理钩子与观测口回读。
type specView[T comparable] struct {
	chanID uint
	spec   T
}

var log = logx.NewSlogLogger("octopus")

// Reconcile 让运行中的循环与 Load 返回的目标集合对齐（幂等，可周期调用）：
// 消失的停止、规格变化的重启、新增的启动。Load 失败时本轮不动（保住现有连接）。
// 组在首次调用时以**当时的 ctx 为根**惰性构造——巡检循环的 ctx 是后台长驻 ctx
// （startReconcileLoop），全部轮次同源；子循环生命周期随之。
func (r *Runner[T]) Reconcile(ctx context.Context) {
	if r.Load == nil || r.IDOf == nil || r.Start == nil {
		return
	}
	specs, err := r.Load(ctx)
	if err != nil {
		log.CtxErrorf(ctx, "[%s] load channels failed: %v", r.Name, err)
		return
	}
	g := r.groupFor(ctx)
	targets := make([]specView[T], 0, len(specs))
	for _, sp := range specs {
		if r.Valid != nil && !r.Valid(sp) {
			continue
		}
		targets = append(targets, specView[T]{chanID: r.IDOf(sp), spec: sp})
	}
	g.Reconcile(targets)
}

// groupFor 惰性构造受管组（首次 Reconcile 的 ctx 为根）。
func (r *Runner[T]) groupFor(ctx context.Context) *supervisor.Group[specView[T]] {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.group == nil {
		r.group = supervisor.NewGroup(ctx,
			func(v specView[T]) string {
				// 身份=通道 ID，规格判据=%v 全量编码——换 token/模板即换键重启
				return fmt.Sprintf("%d:%v", v.chanID, v.spec)
			},
			func(c context.Context, v specView[T]) error {
				defer r.loopStopped(v.chanID) // 任何退出形态都清连接/游标（幂等）
				r.Start(c, v.spec)
				if c.Err() != nil {
					return nil // ctx 取消=优雅结束（停机/spec 变更停旧），不触发重启
				}
				// 无取消的提前返回=意外死亡——交 Supervise 退避重启
				//（旧版要等下一轮 Reconcile 的 done 探活才发现，最长延迟一个巡检周期）
				return fmt.Errorf("[%s] channel %d loop exited without ctx cancellation", r.Name, v.chanID)
			},
			supervisor.WithGroupTask(r.Name),
			supervisor.WithGroupOnRestart(func(id string, restarts int64, _ error, wait time.Duration) {
				chanID, _, _ := strings.Cut(id, ":")
				log.CtxWarnf(context.Background(), "[%s] loop restarting (restarts=%d, wait=%s): channelId=%s",
					r.Name, restarts, wait, chanID)
			}),
		)
	}
	return r.group
}

// loopStopped 循环退出后的清理：关连接/删游标（幂等，任何退出形态都走这里）
func (r *Runner[T]) loopStopped(chanID uint) {
	if r.Stop != nil {
		r.Stop(chanID)
	}
}

// ReplyRenderer 自动回复渲染：按模板 ID 渲染入站消息的回复（模板查询由装配层注入）
type ReplyRenderer func(templateId uint, vars map[string]string) (string, error)

// CommandHandler IM 指令处理（agent 会话确认等）：handled=true 时以 reply 原文回复，不再走自动回复模板
type CommandHandler func(channelID uint, from, chatID, text string) (handled bool, reply string)

// Callbacks 双向机器人共享的入站回调持有：自动回复渲染 + IM 指令处理。
// 内部加锁快照——收消息 goroutine 与 svc 装配并发；各 Manager 直接内嵌复用
// （Set 方法经提升暴露，Manager 不再各写一份锁与快照样板）。
type Callbacks struct {
	mu             sync.RWMutex
	renderReply    ReplyRenderer
	commandHandler CommandHandler
}

// SetReplyRenderer 注入自动回复渲染实现
func (c *Callbacks) SetReplyRenderer(fn ReplyRenderer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renderReply = fn
}

// SetCommandHandler 注入 IM 指令处理器
func (c *Callbacks) SetCommandHandler(fn CommandHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.commandHandler = fn
}

// Renderer 锁内快照自动回复渲染器（nil = 不自动回复）
func (c *Callbacks) Renderer() ReplyRenderer {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.renderReply
}

// Handler 锁内快照指令处理器（nil = 全部消息走自动回复）
func (c *Callbacks) Handler() CommandHandler {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.commandHandler
}

// StopAll 停止全部循环（进程退出/测试清理用）
func (r *Runner[T]) StopAll() {
	r.mu.Lock()
	g := r.group
	r.group = nil // 重建后即全新组
	r.mu.Unlock()
	if g != nil {
		g.Stop()
	}
}

// Running 返回当前受管的通道 ID（测试/运维观测用）
func (r *Runner[T]) Running() []uint {
	r.mu.Lock()
	g := r.group
	r.mu.Unlock()
	if g == nil {
		return nil
	}
	ids := make([]uint, 0, g.Len())
	for _, id := range g.Targets() {
		if n, _, ok := cutChannelID(id); ok {
			ids = append(ids, n)
		}
	}
	return ids
}

// cutChannelID 从库侧键（"<chanID>:<spec>"）回读通道号
func cutChannelID(id string) (uint, string, bool) {
	chanID, _, found := strings.Cut(id, ":")
	if !found {
		return 0, "", false
	}
	n, err := strconv.ParseUint(chanID, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return uint(n), chanID, true
}
