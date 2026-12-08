package engine

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oekit/concurrency/breaker"
	"github.com/stretchr/testify/assert"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
)

// funcAdapter 可编程假适配器：按脚本返回结果，记录调用次数
type funcAdapter struct {
	adapter.ChannelAdapter
	send  func(ctx context.Context, ch adapter.ChannelView, content, msgType string) (*adapter.ChannelSendResult, error)
	calls atomic.Int32
}

func (f *funcAdapter) Type() string                                { return "breaker_fake" }
func (f *funcAdapter) ValidateConfig(map[string]interface{}) error { return nil }
func (f *funcAdapter) Send(ctx context.Context, ch adapter.ChannelView, content, msgType string) (*adapter.ChannelSendResult, error) {
	f.calls.Add(1)
	return f.send(ctx, ch, content, msgType)
}

func breakerChannel(id uint) *models.Channel {
	ch := &models.Channel{Name: "breaker-test", Type: "breaker_fake", Config: `{"rate_limit_per_min":60000}`}
	ch.ID = id
	return ch
}

// alwaysStatus 适配器恒定返回该 HTTP 状态码（nil error，由 normalizeSendError 归一化）
func alwaysStatus(code int) func(context.Context, adapter.ChannelView, string, string) (*adapter.ChannelSendResult, error) {
	return func(context.Context, adapter.ChannelView, string, string) (*adapter.ChannelSendResult, error) {
		return &adapter.ChannelSendResult{StatusCode: code}, nil
	}
}

func TestSendGuarded_TripsOnConsecutiveTransientFailures(t *testing.T) {
	adp := &funcAdapter{send: alwaysStatus(500)}
	ch := breakerChannel(99201)
	ctx := context.Background()

	for i := 0; i < breakerTripConsecutive; i++ {
		_, err := sendGuarded(ctx, ch, adp, "m", "text")
		assert.Error(t, err, "第 %d 次 5xx 应报错", i+1)
		assert.NotErrorIs(t, err, breaker.ErrCircuitOpen, "第 %d 次仍在放行期", i+1)
	}
	assert.Equal(t, int32(breakerTripConsecutive), adp.calls.Load())

	_, err := sendGuarded(ctx, ch, adp, "m", "text")
	assert.ErrorIs(t, err, breaker.ErrCircuitOpen, "连续瞬时失败达阈值后应熔断快速失败")
	assert.Equal(t, int32(breakerTripConsecutive), adp.calls.Load(), "熔断后不应再打到适配器")
}

func TestSendGuarded_BusinessRejectionDoesNotTrip(t *testing.T) {
	adp := &funcAdapter{send: alwaysStatus(400)}
	ch := breakerChannel(99202)
	ctx := context.Background()

	for i := 0; i < breakerTripConsecutive*2; i++ {
		_, err := sendGuarded(ctx, ch, adp, "m", "text")
		assert.EqualError(t, err, "http status 400", "4xx 业务拒绝应原样透出")
		assert.NotErrorIs(t, err, breaker.ErrCircuitOpen, "业务拒绝不计失败样本，不得熔断")
	}
	assert.Equal(t, int32(breakerTripConsecutive*2), adp.calls.Load(), "每次请求都应真实放行")
}

func TestSendGuarded_NetworkErrorCountsAsFailure(t *testing.T) {
	adp := &funcAdapter{send: func(context.Context, adapter.ChannelView, string, string) (*adapter.ChannelSendResult, error) {
		return nil, errors.New("connection refused")
	}}
	ch := breakerChannel(99203)
	ctx := context.Background()

	for i := 0; i < breakerTripConsecutive; i++ {
		_, err := sendGuarded(ctx, ch, adp, "m", "text")
		assert.EqualError(t, err, "connection refused")
	}
	_, err := sendGuarded(ctx, ch, adp, "m", "text")
	assert.ErrorIs(t, err, breaker.ErrCircuitOpen, "网络层瞬时故障同样计入连续失败")
	assert.Equal(t, int32(breakerTripConsecutive), adp.calls.Load())
}

func TestSendGuarded_PassAfterFailDoesNotTrip(t *testing.T) {
	var n atomic.Int32
	adp := &funcAdapter{send: func(context.Context, adapter.ChannelView, string, string) (*adapter.ChannelSendResult, error) {
		// 每 5 次 1 失败：失败样本被成功稀释（比率型不触发），且从不连续（计数型不触发）
		if n.Add(1)%5 == 1 {
			return &adapter.ChannelSendResult{StatusCode: 500}, nil
		}
		return &adapter.ChannelSendResult{StatusCode: 200}, nil
	}}
	ch := breakerChannel(99204)
	ctx := context.Background()

	for i := 0; i < breakerTripConsecutive*5; i++ {
		_, err := sendGuarded(ctx, ch, adp, "m", "text")
		assert.NotErrorIs(t, err, breaker.ErrCircuitOpen)
	}
	assert.Equal(t, int32(breakerTripConsecutive*5), adp.calls.Load(), "稀疏失败不得熔断，全部请求应真实放行")
}

func TestSendOnce_WiresBreaker(t *testing.T) {
	adp := &funcAdapter{send: alwaysStatus(502)}
	ch := breakerChannel(99205)
	ctx := context.Background()
	ResetChannelLimiters()
	defer ResetChannelLimiters()

	for i := 0; i < breakerTripConsecutive; i++ {
		_, err := sendOnce(ctx, adp, ch, "m", "text")
		assert.Error(t, err)
		assert.NotErrorIs(t, err, breaker.ErrCircuitOpen)
		time.Sleep(2 * time.Millisecond) // 让限流桶回填，避免撞突发额度
	}
	_, err := sendOnce(ctx, adp, ch, "m", "text")
	assert.ErrorIs(t, err, breaker.ErrCircuitOpen, "sendOnce 应接通熔断快速失败")
}
