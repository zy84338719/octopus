package engine

// 熔断弹性指标（oekit metrics/resilience）：状态/迁移/拒绝/重试尝试四件套，
// 注册在 oekit metrics.Registry 上随 /metrics 暴露——breaker 库按设计不自带
// 指标上报（doc：「由上层显式接 logx/metrics」），本文件是该接线点。

import (
	"strconv"

	"github.com/oekit/concurrency/breaker"
	"github.com/oekit/metrics"
	"github.com/oekit/metrics/resilience"
)

// breaker 指标的状态跨机转换（oekit metrics#39）：两套状态机数值序不同
// （concurrency/breaker closed/open/half=0/1/2；resilience CircuitState
// closed/half/open=0/1/2），只经 CircuitStateFromBreakerValue，禁裸 int 流转。
// 编译期钉子锚定 breaker 数值序与官方桥一致（谁改序谁构建立刻失败）：
var (
	_ [0]struct{} = [resilience.BreakerValueClosed - int(breaker.StateClosed)]struct{}{}
	_ [0]struct{} = [resilience.BreakerValueOpen - int(breaker.StateOpen)]struct{}{}
	_ [0]struct{} = [resilience.BreakerValueHalfOpen - int(breaker.StateHalfOpen)]struct{}{}
)

// breakerMetrics 指标族（namespace=octopus）：
// octopus_breaker_state{channel_type,channel_id}（0 closed/1 half_open/2 open）、
// octopus_breaker_transitions_total{...,from,to}、octopus_breaker_rejected_total{...}、
// octopus_retry_attempts_total{...}。
var breakerMetrics = resilience.NewMetrics(metrics.Registry, "octopus")

// circuitState 把 breaker.State 经官方桥转为 resilience.CircuitState。
// 非法值 ok=false——宁可缺一笔指标也不写错位状态（上游转换桥的 no-silent-default 语义）。
func circuitState(s breaker.State) (resilience.CircuitState, bool) {
	cs, err := resilience.CircuitStateFromBreakerValue(int(s))
	if err != nil {
		return 0, false
	}
	return cs, true
}

// breakerKind 熔断指标的 channel_id 标签值
func breakerKind(channelId uint) string {
	return strconv.FormatUint(uint64(channelId), 10)
}

// initBreakerSeries 为 (channel_type, channel_id) 预写 breaker_state=0
// （metrics#138 InitService）：序列从熔断器创建即存在，「新通道尚未投递」
// 的窗口看板不空白、state==2 类告警无盲区。幂等——已写过（含状态已推进）
// 即跳过，不把 gauge 打回 closed。
func initBreakerSeries(channelType string, channelId uint) {
	breakerMetrics.InitService(channelType, breakerKind(channelId))
}

// observeBreakerState 一次投递样本后的熔断状态 gauge 对齐（保险层）。
// 迁移计数已由状态迁移钩子 onChannelBreakerStateChange 在状态机内恰一次
// 记录（ObserveTransitionTyped 顺带刷新 gauge）——本处不再对比 from/to
// （并发同通道发送下样本前后对比会重记/错记迁移，见钩子注释），只在样本
// 点兜底对齐当前状态。
func observeBreakerState(channelType string, channelId uint, state breaker.State) {
	cs, ok := circuitState(state)
	if !ok {
		return
	}
	breakerMetrics.ObserveBreakerStateTyped(channelType, breakerKind(channelId), cs)
}

// observeBreakerRejected 熔断开闸期的调用拒绝计数
func observeBreakerRejected(channelType string, channelId uint) {
	breakerMetrics.ObserveRejected(channelType, breakerKind(channelId))
}

// observeRetryAttempt 额外重试尝试计数（不含首次）
func observeRetryAttempt(channelType string, channelId uint) {
	breakerMetrics.ObserveRetry(channelType, breakerKind(channelId))
}
