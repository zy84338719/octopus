package engine

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oekit/concurrency/breaker"
)

// 通道发送熔断（oekit concurrency/breaker）：同一通道对一个下游端点，独立熔断。
//
// 触发口径（Google SRE 概率式 + 连续失败并联）：
//   - 只统计真实投递结果（adp.Send 的 HTTP 交互）：5xx/429/网络故障记失败样本，
//     4xx 业务拒绝与成功记 Pass——下游在线但拒了请求，不是「下游挂了」；
//   - 连续失败阈值 breakerTripConsecutive 是低频通知通道的主触发器（比率型窗口
//     在稀疏流量下样本不足，连续失败是更早的故障信号）。
//
// 行为：开闸期间 Allow 拒绝（ErrCircuitOpen）快速失败，不再对死端点做重试风暴；
// 每隔 forcePass（缺省 1s）强制放行一次探活，恢复即自动关闸。
const (
	// breakerTripConsecutive 连续瞬时失败触发阈值（与 SRE 比率型并联，0=关闭）
	breakerTripConsecutive = 5
	// breakerRetryDefer 熔断拒绝后 outbox 顺延节奏：开闸期不烧重试预算，
	// 按略短于冷却期（缺省 = probeTimeout = 1m）的节奏回来看探活结果
	breakerRetryDefer = 30 * time.Second
)

// channelSendBreakerPrefix channel_send: 名前缀——状态迁移钩子的入参只有
// name，按此前缀解析 channel_id（回调与本文件的命名同源，改前缀两处同步）。
const channelSendBreakerPrefix = "channel_send:"

// breakerTypeRegistry channel_id → channel_type：状态迁移钩子反查指标标签
// （钩子入参不含类型）。channelSendBreaker 每次取熔断器时刷新——通道类型经
// channel update 变更后下一次发送即生效；迁移只发生在发送路径上，钩子
// 触发时必已登记（取熔断器先于任何 Allow/Fail）。
var breakerTypeRegistry sync.Map // uint → string

// channelSendBreaker 按通道 ID 取共享熔断器。GetBreaker 同名共享、首参定配置——
// 各调用点必须传同一组 opts（指纹冲突会告警且以首建为准；函数字段不进指纹，
// 状态钩子接线不构成配置冲突，见 breaker configFingerprint 注释）。
func channelSendBreaker(channelId uint, channelType string) breaker.Breaker {
	breakerTypeRegistry.Store(channelId, channelType)
	// 序列预写（metrics#138 InitService）：熔断器首建即有 breaker_state=0
	// 序列——「新通道还没发过消息」的窗口看板不空白、state==2 类告警无盲区；
	// 幂等（已写过跳过，不把已推进的状态打回 closed）。
	initBreakerSeries(channelType, channelId)
	return breaker.GetBreaker(channelSendBreakerPrefix+strconv.FormatUint(uint64(channelId), 10),
		breaker.WithConsecutiveFailures(breakerTripConsecutive),
		breaker.WithBreakerStateChangeHandler(onChannelBreakerStateChange),
	)
}

// onChannelBreakerStateChange 状态迁移钩子（concurrency#351）：状态机锁内
// 同步执行（setStateLocked 在写完新状态后调用，defer 解锁下 panic 不会楔死
// 实例，但按库契约仍保证不 panic）——只做指标观察：prom 写入轻量、不回调
// breaker 本体（反向调用同一 breaker 会死锁）。
//
// 迁移计数从「样本后对比 from/to」迁到此处（原实现在并发同通道发送下会
// 重记：两个 goroutine 各自从 closed 记一次 closed→open；会错记：Allow 的
// open→half-open 与 Pass 的 half-open→closed 被压成一条 open→closed），
// 钩子在状态机内恰一次、与状态写入同序。
func onChannelBreakerStateChange(name string, from, to breaker.State) {
	idStr, ok := strings.CutPrefix(name, channelSendBreakerPrefix)
	if !ok {
		return // 非本族 name：宁缺勿错标签
	}
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		return
	}
	v, ok := breakerTypeRegistry.Load(uint(id))
	if !ok {
		return // 未登记（理论不可达：迁移只发生在发送路径，登记先于取熔断器）
	}
	fromCS, okFrom := circuitState(from)
	toCS, okTo := circuitState(to)
	if !okFrom || !okTo {
		return // 非法状态端点不写指标（宁缺勿错位）
	}
	breakerMetrics.ObserveTransitionTyped(v.(string), breakerKind(uint(id)), fromCS, toCS)
}
