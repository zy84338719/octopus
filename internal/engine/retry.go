package engine

import (
	"errors"
	"fmt"
	"time"

	"github.com/oekit/concurrency/breaker"
	retry "github.com/oekit/concurrency/retry"
	retryhttpx "github.com/oekit/concurrency/retry/httpx"

	"github.com/zy84338719/octopus/internal/adapter"
)

// 重试策略常量（同步路径内联重试；异步路径由 outbox worker 按 next_retry_at 调度）
const (
	// maxSyncRetries 同步发送的最大重试次数（总尝试 = 1 + maxSyncRetries）
	maxSyncRetries = 3
	// retryBaseDelay 首次失败后的退避基数，按 2^n 指数增长
	retryBaseDelay = 500 * time.Millisecond
	// retryMaxDelay 单次退避上限（异步重试调度同样适用）
	retryMaxDelay = 10 * time.Second
)

// IsRetryableSendError 错误分类：429/5xx/网络层错误（无状态码）可重试，4xx 业务拒绝不重试。
// statusCode 取适配器返回的 ChannelSendResult.StatusCode（无 HTTP 交互的失败为 0）。
// 状态码判定委托 oekit retry/httpx.Retryable（429/5xx 单一事实源，含 500-599 边界）。
// 熔断开闸哨兵优先于状态码（concurrency v0.40 #377 口径收编）：开闸期重试
// 只会空烧退避预算，按不可重试处理——outbox 路径对哨兵另有 30s 顺延特判
// （见 outbox.deliver，不进终态），此处兜底任何漏特判的调用点。
func IsRetryableSendError(statusCode int, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, breaker.ErrCircuitOpen) {
		return false
	}
	// 无 HTTP 状态码 = 网络层/传输层失败（超时、连接拒绝、DNS 等），视为瞬时故障
	if statusCode == 0 {
		return true
	}
	return retryhttpx.Retryable(statusCode)
}

// normalizeSendError 统一投递结果语义：适配器只回状态码不回 error 时，
// 4xx/5xx 同样视为发送失败（防止 HTTP 层错误被记成 success）。
// StatusCode 为 0 的通道（SMTP/WS 长连接等非 HTTP 适配器）不受影响。
func normalizeSendError(result *adapter.ChannelSendResult, err error) error {
	if err != nil {
		return err
	}
	if result != nil && result.StatusCode >= 400 {
		return fmt.Errorf("http status %d", result.StatusCode)
	}
	return nil
}

// outboxRetryConfig 异步路径（outbox 按 next_retry_at 调度）与同步路径同一份
// 退避参数：500ms 起指数翻倍、10s 封顶。预计算委托 retry.Backoff（#128 的
// 预计算面，与 retry.Do 实跑同一条公式实现——不存在「库内改了手抄版没改」的
// 漂移；attempt 口径从 1 起计，send_log.RetryCount 从 0 起计，调用点 +1 对齐）。
var outboxRetryConfig = retry.Config{
	Delay:       retryBaseDelay,
	Exponential: true,
	MaxDelay:    retryMaxDelay,
}

// retryHintMaxDelay 服务端 Retry-After 的采纳上限：限流窗口通常分钟级，
// 但不应让异常响应把行钉在队列里数小时。普通指数退避仍按 retryMaxDelay 封顶。
const retryHintMaxDelay = 5 * time.Minute

// retryAfterHint 把适配器解析出的 Retry-After 建议装进 error 链，
// 经 retry.Config.DelayHint 单源参与退避计算（concurrency v0.43.0 契约：
// 建议值优先、MaxDelay 封顶、不叠抖动）。
type retryAfterHint struct{ d time.Duration }

func (h retryAfterHint) Error() string { return "retry-after hint" }

// outboxHintRetryConfig 带服务端建议的预计算退避配置。
var outboxHintRetryConfig = retry.Config{
	Delay:       retryBaseDelay,
	Exponential: true,
	MaxDelay:    retryHintMaxDelay,
	DelayHint: func(err error) (time.Duration, bool) {
		var h retryAfterHint
		if errors.As(err, &h) && h.d > 0 {
			return h.d, true
		}
		return 0, false
	},
}
