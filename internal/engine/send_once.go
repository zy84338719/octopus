package engine

// 单次投递尝试的共享实现：同步 dispatcher（重试循环内）与 outbox worker（单次尝试）走同一代码路径，
// 保证限流、错误归一化语义在两条发送路径上不漂移。

import (
	"context"
	"errors"

	"github.com/oekit/concurrency/breaker"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
)

// errChannelRateLimited 限流配额未获取（无状态码 → IsRetryableSendError 按可重试处理）
var errChannelRateLimited = errors.New("channel rate limited")

// MsgTypeCard 卡片消息类型：请求"把内容升级为富格式卡片"的意图声明。
// 适配器无 CardBuilder 能力时由 sendOnce 回退 markdown。
const MsgTypeCard = "card"

// sendOnce 限流配额内的一次适配器发送（含错误归一化与熔断记账）。
// 适配器查找与通道解密由调用方先做：查找失败是确定性失败（不入重试），
// 解密同理；限流拿不到配额返回普通 error（无状态码 → 按可重试网络错误分类）。
func sendOnce(ctx context.Context, adp adapter.ChannelAdapter, ch *models.Channel, content, msgType string) (*adapter.ChannelSendResult, error) {
	if !acquireChannelSendSlot(ch.ID, ch.Type, parseRateLimitPerMin(ch.Config)) {
		return nil, errChannelRateLimited
	}
	effectiveContent, effectiveType := content, msgType
	if msgType == MsgTypeCard {
		// 富格式意图（P3⑤）：适配器有卡片构建能力则升级为原生卡片，
		// 否则回退 markdown——内容不丢，只降展示形态
		effectiveType = "markdown"
		if cb, ok := adp.(CardBuilder); ok {
			if card, built := cb.BuildCard(content); built {
				effectiveContent, effectiveType = card, cb.CardMsgType()
			}
		}
	}
	return sendGuarded(ctx, ch, adp, effectiveContent, effectiveType)
}

// sendGuarded 熔断保护的一次适配器调用：Allow 放行后执行 Send，
// 按结果回填熔断样本（口径见 breaker.go——只统计真实投递结果）。
// 熔断开闸时返回 ErrCircuitOpen（可 errors.Is），不做 HTTP 调用。
// 熔断状态/迁移/拒绝经 oekit metrics/resilience 输出（resilience_metrics.go）。
func sendGuarded(ctx context.Context, ch *models.Channel, adp adapter.ChannelAdapter, content, msgType string) (*adapter.ChannelSendResult, error) {
	b := channelSendBreaker(ch.ID, ch.Type)
	promise, allowErr := b.Allow(ctx)
	if allowErr != nil {
		if errors.Is(allowErr, breaker.ErrCircuitOpen) {
			observeBreakerRejected(ch.Type, ch.ID)
		}
		return nil, allowErr // ErrCircuitOpen（快速失败）或 ctx 取消
	}
	result, sendErr := adp.Send(ctx, ch, content, msgType)
	sendErr = normalizeSendError(result, sendErr)
	statusCode := 0
	if result != nil {
		statusCode = result.StatusCode
	}
	// 样本分类：成功、4xx 业务拒绝、ctx 取消（本次尝试无结论）→ Pass；
	// 5xx/429/网络故障等瞬时故障 → Fail，累计触发熔断
	if sendErr == nil || ctx.Err() != nil || !IsRetryableSendError(statusCode, sendErr) {
		promise.Pass()
	} else {
		promise.Fail()
	}
	// 迁移计数在状态迁移钩子（onChannelBreakerStateChange）内恰一次记录，
	// 本处只对齐当前状态 gauge（保险层，语义见 observeBreakerState 注释）
	observeBreakerState(ch.Type, ch.ID, b.State())
	return result, sendErr
}

// CardBuilder 富格式构建能力（可选，P3⑤ 同源多格式）：把渲染后的 markdown 升级为
// 该平台的原生卡片 JSON。msgType=card 时由 sendOnce 消费——命中则改发原生卡片，
// 未实现或构建失败回退 markdown。接口定义在消费方（engine），适配器隐式实现。
type CardBuilder interface {
	// CardMsgType 构建产物对应的适配器原生消息类型（如飞书的 "interactive"）
	CardMsgType() string
	// BuildCard markdown → 平台卡片 JSON；ok=false 表示内容无可解析结构，调用方回退
	BuildCard(content string) (cardJSON string, ok bool)
}
