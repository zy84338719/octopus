// Package keyedlimiter 按键令牌桶限流注册表：octopus 侧薄适配，
// 桶实现 / 容量护栏 / 空闲回收 / 速率元数据 / Retry-After 探测全部由
// github.com/oekit/concurrency/ratelimit 的 KeyedLimiterOf 承载
// （原手搓实现已于 2026-10-18 收编下线，见 concurrency#3）。
//
// #141（v0.25.0）落地后影子 rates 表退役：速率元数据以库内登记为事实单源，
// 每次调用传入当前配置值即可，热更比对与换桶由库侧完成（元数据一致不动桶、
// 零分配；不一致或新 key 走护栏内登记）。
//
// #443（concurrency v0.44.0）落地后三件套胶水也退役：AllowWithRateWithRetryAfter
// 一次锁内完成「速率热更判定 + 容量护栏 + 令牌探测 + Retry-After」，overCap
// 显式化——不再需要 ReplaceIfChanged 的 false 二义反解（并发换速窗口内会把
// 已登记 key 误判成表满）。
//
// 本层仅剩三句胶水：
//   - perMin <= 0 用 defaultPerMin 兜底（库侧 rate<=0 是 panic 的启动即暴露语义）
//   - 表满拒绝时建议的 Retry-After 秒数（库侧只判满，建议值是产品口径）
//   - Reset 的整表替换（库侧 Close(ctx) + 重建，测试/运维复位用）
//
// 消费方：engine 通道发送限流、middleware 入站 token 限速、middleware API key 限速。
package keyedlimiter

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/oekit/concurrency/ratelimit"
	"golang.org/x/time/rate"
)

// Registry 按键令牌桶注册表，并发安全。
type Registry[K comparable] struct {
	mu             sync.Mutex // 仅守护 Reset 的整表重建（读路径全在库内）
	kl             *ratelimit.KeyedLimiterOf[K]
	burst          int
	defaultPerMin  int
	maxEntries     int           // 0 = 不限；表满拒绝未登记 key（已登记不受影响）
	fullRetryAfter int           // 表满拒绝时建议的 Retry-After 秒数
	idleTTL        time.Duration // 0 = 交由库默认清理节奏
}

// Option 注册表可选能力（作用于非泛型配置）
type Option func(*registryConfig)

type registryConfig struct {
	maxEntries     int
	fullRetryAfter int
	idleTTL        time.Duration
}

// WithMaxEntries 桶表条目上限（随机 key 洪水下的内存护栏）。
// 表满以 fullRetryAfterSeconds 建议等待拒绝未登记 key（库侧先回收空闲条目再判满）。
func WithMaxEntries(max, fullRetryAfterSeconds int) Option {
	return func(c *registryConfig) {
		c.maxEntries = max
		if fullRetryAfterSeconds > 0 {
			c.fullRetryAfter = fullRetryAfterSeconds
		}
	}
}

// WithIdleTTL 条目空闲回收时间（回收判定与清理节奏由库侧维护）
func WithIdleTTL(ttl time.Duration) Option {
	return func(c *registryConfig) { c.idleTTL = ttl }
}

// New 创建注册表。burst 允许的小突发条数；defaultPerMin 兜底每分钟配额。
func New[K comparable](burst, defaultPerMin int, opts ...Option) *Registry[K] {
	cfg := registryConfig{fullRetryAfter: 60}
	for _, opt := range opts {
		opt(&cfg)
	}
	r := &Registry[K]{
		burst:          burst,
		defaultPerMin:  defaultPerMin,
		maxEntries:     cfg.maxEntries,
		fullRetryAfter: cfg.fullRetryAfter,
		idleTTL:        cfg.idleTTL,
	}
	r.kl = r.newKeyed()
	return r
}

func (r *Registry[K]) newBucket(perMin int) ratelimit.Limiter {
	return ratelimit.NewTokenBucket(
		rate.Every(time.Minute/time.Duration(perMin)),
		r.burst,
	)
}

func (r *Registry[K]) newKeyed() *ratelimit.KeyedLimiterOf[K] {
	opts := []ratelimit.KeyedOption[K]{}
	if r.maxEntries > 0 {
		opts = append(opts,
			ratelimit.WithMaxEntries[K](r.maxEntries),
			ratelimit.WithOverCapRetryAfter[K](time.Duration(r.fullRetryAfter)*time.Second),
		)
	}
	if r.idleTTL > 0 {
		opts = append(opts, ratelimit.WithIdleTTL[K](r.idleTTL))
	}
	return ratelimit.NewKeyedLimiterOf[K](
		func() ratelimit.Limiter { return r.newBucket(r.defaultPerMin) },
		opts...,
	)
}

// normRate perMin <= 0 用兜底配额（库侧 rate<=0 为 panic 的启动即暴露语义）
func (r *Registry[K]) normRate(perMin int) int {
	if perMin <= 0 {
		return r.defaultPerMin
	}
	return perMin
}

// Allow 非阻塞获取配额；perMin 为本次调用时点的当前配置速率，
// 与 key 已登记速率不一致即热更（库侧比对换桶，#141）。
func (r *Registry[K]) Allow(key K, perMin int) bool {
	perMin = r.normRate(perMin)
	return r.kl.AllowWithRate(key, int64(perMin), func() ratelimit.Limiter { return r.newBucket(perMin) })
}

// AllowWithRetryAfter 获取配额；拒绝时返回建议 Retry-After 秒数（向上取整、至少 1）。
// 拒绝场景含令牌耗尽（库内部 Reserve→Cancel 探测，不消耗令牌）与表满护栏。
//
// concurrency v0.44.0 起改走组合入口 AllowWithRateWithRetryAfter（concurrency#443）：
// 速率热更判定 + 容量护栏 + 令牌探测一次锁内完成，overCap 显式化——
// ReplaceIfChanged 的 false 二义与 CurrentRate 反解的 TOCTOU 胶水退役。
func (r *Registry[K]) AllowWithRetryAfter(key K, perMin int) (int, bool) {
	perMin = r.normRate(perMin)
	wait, ok, overCap := r.kl.AllowWithRateWithRetryAfter(key, int64(perMin),
		func() ratelimit.Limiter { return r.newBucket(perMin) })
	if ok {
		return 0, true
	}
	if overCap {
		// 表满拒绝未登记 key：产品口径的保守建议（库侧 Wait 取 WithOverCapRetryAfter，
		// 与 fullRetryAfter 同源；保留显式分支便于未来两者分叉）
		return r.fullRetryAfter, false
	}
	return int(math.Max(1, math.Ceil(wait.Seconds()))), false
}

// Reset 清空全部桶（测试 fixture 与运维手动复位用）：整表重建，旧清理协程经 Close 停止。
func (r *Registry[K]) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.kl
	r.kl = r.newKeyed()
	// concurrency v0.42.0 起 KeyedLimiterOf.Close 对齐仓规 Close(ctx) error；
	// Reset 是整表替换而非进程停机，无需业务 ctx（库侧不排空、错误恒 nil）。
	_ = old.Close(context.Background())
}

// Len 当前登记条目数（观测用）
func (r *Registry[K]) Len() int {
	return r.kl.Len()
}
