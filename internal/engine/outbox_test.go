package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"github.com/oekit/concurrency/breaker"
	"github.com/oekit/concurrency/retry"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/testdb"
)

// fakeChannelAdapter 可编程假适配器：前 failTimes 次调用按 failCode/failErr 失败，之后成功
type fakeChannelAdapter struct {
	typeName       string
	failTimes      int32
	failCode       int
	failErr        error
	failRetryAfter time.Duration // 失败结果携带的 Retry-After 建议（0=不携带）
	calls          atomic.Int32
}

func (f *fakeChannelAdapter) Type() string { return f.typeName }

func (f *fakeChannelAdapter) ValidateConfig(config map[string]interface{}) error { return nil }

func (f *fakeChannelAdapter) Send(ctx context.Context, channel adapter.ChannelView, content string, msgType string) (*adapter.ChannelSendResult, error) {
	n := f.calls.Add(1)
	if n <= f.failTimes {
		return &adapter.ChannelSendResult{StatusCode: f.failCode, RetryAfter: f.failRetryAfter}, f.failErr
	}
	return &adapter.ChannelSendResult{StatusCode: 200}, nil
}

// setupOutboxFixture 临时 sqlite + 全量仓储容器（单源 internal/testdb.Setup，
// 含 MaxOpenConns(1) 并发写护栏与 repository.Default 注入/还原）。
// 限流桶按通道 ID（跨用例会复用自增 ID）进程级共享，先清空避免用例间串扰。
func setupOutboxFixture(t *testing.T) *gorm.DB {
	t.Helper()
	ResetChannelLimiters()
	db, _ := testdb.Setup(t)
	return db
}

func newTestWorker(db *gorm.DB) *OutboxWorker {
	return &OutboxWorker{
		repo:       repository.Default,
		Interval:   time.Hour, // 测试直接调 tick，不跑主循环
		Batch:      50,
		MaxRetries: defaultMaxRetries,
		StaleAfter: defaultStaleSendingAfter,
	}
}

func mustChannel(t *testing.T, db *gorm.DB, name, chType, cfg string) *models.Channel {
	t.Helper()
	ch := &models.Channel{Name: name, Type: chType, Config: cfg, Status: 1}
	assert.Nil(t, db.Create(ch).Error)
	return ch
}

func sendLogByChannel(t *testing.T, db *gorm.DB, channelId uint) *models.SendLog {
	t.Helper()
	var lg models.SendLog
	err := db.Where("channel_id = ?", channelId).Order("id DESC").First(&lg).Error
	assert.Nil(t, err)
	return &lg
}

func TestIsRetryableSendError(t *testing.T) {
	cases := []struct {
		code int
		err  error
		want bool
	}{
		{200, nil, false},
		{0, errors.New("timeout"), true},
		{429, errors.New("rate"), true},
		{500, errors.New("boom"), true},
		{503, errors.New("boom"), true},
		{400, errors.New("bad request"), false},
		{401, errors.New("unauthorized"), false},
		{403, errors.New("forbidden"), false},
		// 2xx + error = 适配器内部失败（响应解析/签名等），非传输层瞬时故障，不重试
		{200, errors.New("parse response"), false},
		// 熔断开闸哨兵优先于状态码（concurrency#377 口径）：开闸期重试只空烧退避预算
		{0, breaker.ErrCircuitOpen, false},
		{503, fmt.Errorf("wrap: %w", breaker.ErrCircuitOpen), false},
	}
	for _, c := range cases {
		assert.DeepEqual(t, c.want, IsRetryableSendError(c.code, c.err))
	}
}

// TestOutboxBackoffSequence 异步退避序列契约：RetryCount（从 0 起）→ retry.Backoff
// attempt（从 1 起）的映射 500ms → 1s → 2s → 4s …，封顶 retryMaxDelay。
// 序列是 next_retry_at 调度的对外承诺，手搓版收编后语义必须钉住不漂。
func TestOutboxBackoffSequence(t *testing.T) {
	assert.DeepEqual(t, 500*time.Millisecond, retry.Backoff(outboxRetryConfig, 0+1))
	assert.DeepEqual(t, 1*time.Second, retry.Backoff(outboxRetryConfig, 1+1))
	assert.DeepEqual(t, 2*time.Second, retry.Backoff(outboxRetryConfig, 2+1))
	assert.DeepEqual(t, 4*time.Second, retry.Backoff(outboxRetryConfig, 3+1))
	// 指数增长封顶
	assert.DeepEqual(t, retryMaxDelay, retry.Backoff(outboxRetryConfig, 30+1))

	// 服务端 Retry-After 建议优先（DelayHint 契约），含上限封顶
	assert.DeepEqual(t, 90*time.Second,
		retry.Delay(outboxHintRetryConfig, 1, retryAfterHint{d: 90 * time.Second}))
	assert.DeepEqual(t, retryHintMaxDelay,
		retry.Delay(outboxHintRetryConfig, 1, retryAfterHint{d: time.Hour}))
	// 未携带建议时回落到普通指数退避
	assert.DeepEqual(t, 500*time.Millisecond,
		retry.Delay(outboxHintRetryConfig, 1, nil))
}

// TestOutboxRetryAfterHint 429 + Retry-After 时 next_retry_at 采纳服务端建议，
// 而不是固定 500ms 重打限流窗口；超过 retryHintMaxDelay 的异常建议被封顶。
func TestOutboxRetryAfterHint(t *testing.T) {
	for _, tc := range []struct {
		name string
		hint time.Duration
		want time.Duration
	}{
		{"采纳 90s", 90 * time.Second, 90 * time.Second},
		{"超上限封顶", time.Hour, retryHintMaxDelay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupOutboxFixture(t)
			fake := &fakeChannelAdapter{
				typeName:       "engine_test_hint",
				failTimes:      1,
				failCode:       429,
				failErr:        errors.New("too many requests"),
				failRetryAfter: tc.hint,
			}
			adapter.RegisterChannelAdapter("engine_test_hint", fake)

			ch := mustChannel(t, db, "目标", "engine_test_hint", `{}`)
			worker := newTestWorker(db)
			ctx := context.Background()

			_, _, err := worker.Enqueue(ctx, []uint{ch.ID}, "hello", "", 0, "u1", "", "", 0)
			assert.Nil(t, err)

			worker.Tick(ctx)
			lg := sendLogByChannel(t, db, ch.ID)
			assert.DeepEqual(t, models.SendStatusPending, lg.Status)
			if lg.NextRetryAt == nil {
				t.Fatalf("expected next_retry_at set")
			}
			got := time.Until(*lg.NextRetryAt)
			if got < tc.want-5*time.Second || got > tc.want+5*time.Second {
				t.Fatalf("next_retry_at 未采纳 Retry-After 建议：got %v, want ~%v", got, tc.want)
			}
		})
	}
}

// TestOutboxDeliverSuccess 入队即投递成功
func TestOutboxDeliverSuccess(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	ch := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)

	queued, dup, err := worker.Enqueue(context.Background(), []uint{ch.ID}, "hello", "", 0, "u1", "", "", 0)
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, queued)
	assert.DeepEqual(t, false, dup)

	worker.Tick(context.Background())

	lg := sendLogByChannel(t, db, ch.ID)
	assert.DeepEqual(t, models.SendStatusSuccess, lg.Status)
	assert.DeepEqual(t, int32(1), fake.calls.Load())
}

// TestOutboxRetryBackoffThenSuccess 可重试失败退避重发，最终成功
func TestOutboxRetryBackoffThenSuccess(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test", failTimes: 2, failCode: 500, failErr: errors.New("boom")}
	adapter.RegisterChannelAdapter("engine_test", fake)

	ch := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)
	ctx := context.Background()

	_, _, err := worker.Enqueue(ctx, []uint{ch.ID}, "hello", "", 0, "u1", "", "", 0)
	assert.Nil(t, err)

	// 第一次 tick：失败 → pending + retry_count=1 + next_retry_at
	worker.Tick(ctx)
	lg := sendLogByChannel(t, db, ch.ID)
	assert.DeepEqual(t, models.SendStatusPending, lg.Status)
	assert.DeepEqual(t, 1, lg.RetryCount)
	if lg.NextRetryAt == nil {
		t.Fatalf("expected next_retry_at set")
	}

	// 把 next_retry_at 拨到过去，第二次 tick 仍失败 → retry_count=2
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id = ?", lg.ID).
		Update("next_retry_at", time.Now().Add(-time.Minute)).Error)
	worker.Tick(ctx)
	lg = sendLogByChannel(t, db, ch.ID)
	assert.DeepEqual(t, models.SendStatusPending, lg.Status)
	assert.DeepEqual(t, 2, lg.RetryCount)

	// 第三次 tick：适配器成功 → success
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id = ?", lg.ID).
		Update("next_retry_at", time.Now().Add(-time.Minute)).Error)
	worker.Tick(ctx)
	lg = sendLogByChannel(t, db, ch.ID)
	assert.DeepEqual(t, models.SendStatusSuccess, lg.Status)
	assert.DeepEqual(t, int32(3), fake.calls.Load())
}

// TestOutboxFallbackOnNonRetryable 4xx 不重试，终态失败后降级投递到 fallback 通道
func TestOutboxFallbackOnNonRetryable(t *testing.T) {
	db := setupOutboxFixture(t)
	bad := &fakeChannelAdapter{typeName: "engine_test_bad", failTimes: 100, failCode: 401, failErr: errors.New("unauthorized")}
	good := &fakeChannelAdapter{typeName: "engine_test_good"}
	adapter.RegisterChannelAdapter("engine_test_bad", bad)
	adapter.RegisterChannelAdapter("engine_test_good", good)

	fallback := mustChannel(t, db, "降级通道", "engine_test_good", `{}`)
	main := mustChannel(t, db, "主通道", "engine_test_bad",
		`{"fallback_channel_ids":[`+fmt.Sprint(fallback.ID)+`]}`)

	worker := newTestWorker(db)
	ctx := context.Background()
	_, _, err := worker.Enqueue(ctx, []uint{main.ID}, "hello", "", 0, "u1", "", "", 0)
	assert.Nil(t, err)

	// 第一次 tick：401 不可重试 → 主行终态 failed + 降级行入队
	worker.Tick(ctx)
	mainLog := sendLogByChannel(t, db, main.ID)
	assert.DeepEqual(t, models.SendStatusFailed, mainLog.Status)
	assert.DeepEqual(t, 0, mainLog.RetryCount)
	assert.DeepEqual(t, int32(1), bad.calls.Load())

	// 第二次 tick：降级行投递成功，标记 fallback_from 且不再二次降级
	worker.Tick(ctx)
	fbLog := sendLogByChannel(t, db, fallback.ID)
	assert.DeepEqual(t, models.SendStatusSuccess, fbLog.Status)
	assert.DeepEqual(t, main.ID, fbLog.FallbackFrom)
	assert.DeepEqual(t, "hello", fbLog.Payload)
	assert.DeepEqual(t, int32(1), good.calls.Load())
}

// TestOutboxNoFallbackFromFallbackRow 降级行再失败不二次降级
func TestOutboxNoFallbackFromFallbackRow(t *testing.T) {
	db := setupOutboxFixture(t)
	bad := &fakeChannelAdapter{typeName: "engine_test_bad", failTimes: 100, failCode: 400, failErr: errors.New("bad")}
	adapter.RegisterChannelAdapter("engine_test_bad", bad)

	a := mustChannel(t, db, "A", "engine_test_bad", `{}`)
	b := mustChannel(t, db, "B", "engine_test_bad", `{}`)
	assert.Nil(t, db.Model(a).Update("config", `{"fallback_channel_ids":[`+fmt.Sprint(b.ID)+`]}`).Error)

	worker := newTestWorker(db)
	ctx := context.Background()
	// 直接以降级语义入队（fallbackFrom=a.ID），b 失败后不应再产生新行
	_, _, err := worker.Enqueue(ctx, []uint{b.ID}, "hello", "", 0, "u1", "", "", a.ID)
	assert.Nil(t, err)
	worker.Tick(ctx)

	var count int64
	assert.Nil(t, db.Model(&models.SendLog{}).Count(&count).Error)
	assert.DeepEqual(t, int64(1), count)
	lg := sendLogByChannel(t, db, b.ID)
	assert.DeepEqual(t, models.SendStatusFailed, lg.Status)
}

// TestOutboxStaleSendingRecovery 卡死在 sending 的陈旧行被放回队列重投
func TestOutboxStaleSendingRecovery(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	ch := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)
	ctx := context.Background()

	row := &models.SendLog{
		Status:    models.SendStatusSending,
		Payload:   "hello",
		NodeId:    "dead-node",
		ChannelId: ch.ID,
	}
	assert.Nil(t, db.Create(row).Error)
	// updated_at 拨到过期
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id = ?", row.ID).
		Update("updated_at", time.Now().Add(-worker.StaleAfter-time.Minute)).Error)

	worker.Tick(ctx)

	var recovered models.SendLog
	assert.Nil(t, db.First(&recovered, row.ID).Error)
	assert.DeepEqual(t, models.SendStatusSuccess, recovered.Status)
	assert.DeepEqual(t, int32(1), fake.calls.Load())
}

// TestEnqueueIdempotency 幂等键去重：同键重复入队只落一行
func TestEnqueueIdempotency(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	ch := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)
	ctx := context.Background()

	q1, dup1, err := worker.Enqueue(ctx, []uint{ch.ID}, "hello", "", 0, "u1", "", "key-1", 0)
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, q1)
	assert.DeepEqual(t, false, dup1)

	q2, dup2, err := worker.Enqueue(ctx, []uint{ch.ID}, "hello", "", 0, "u1", "", "key-1", 0)
	assert.Nil(t, err)
	assert.DeepEqual(t, 0, q2)
	assert.DeepEqual(t, true, dup2)

	var count int64
	assert.Nil(t, db.Model(&models.SendLog{}).Count(&count).Error)
	assert.DeepEqual(t, int64(1), count)
}

// TestDispatcherIdempotencyReplay 同步发送幂等回放：同键二次 Dispatch 不再真实发送
func TestDispatcherIdempotencyReplay(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	d := NewChannelDispatcher(repository.Default)
	ch := mustChannel(t, db, "目标", "engine_test", `{}`)
	ctx := context.Background()

	resp1, err := d.Dispatch(ctx, &SendRequest{ChannelIds: []uint{ch.ID}, Content: "hello", IdempotencyKey: "idem-1", Uid: "u1", Role: "admin"})
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, resp1.Success)
	assert.DeepEqual(t, false, resp1.Duplicated)
	assert.DeepEqual(t, int32(1), fake.calls.Load())

	resp2, err := d.Dispatch(ctx, &SendRequest{ChannelIds: []uint{ch.ID}, Content: "hello", IdempotencyKey: "idem-1", Uid: "u1", Role: "admin"})
	assert.Nil(t, err)
	assert.DeepEqual(t, true, resp2.Duplicated)
	assert.DeepEqual(t, 1, resp2.Success)
	assert.DeepEqual(t, models.SendStatusSuccess, resp2.Results[0].Status)
	// 未再真实发送
	assert.DeepEqual(t, int32(1), fake.calls.Load())

	var count int64
	assert.Nil(t, db.Model(&models.SendLog{}).Count(&count).Error)
	assert.DeepEqual(t, int64(1), count)
}

// TestDispatcherRetryOnServerError 同步路径：5xx 重试后成功，RetryCount 记录重试次数
func TestDispatcherRetryOnServerError(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test", failTimes: 1, failCode: 503, failErr: errors.New("unavailable")}
	adapter.RegisterChannelAdapter("engine_test", fake)
	d := NewChannelDispatcher(repository.Default)
	ch := mustChannel(t, db, "目标", "engine_test", `{}`)

	resp, err := d.Dispatch(context.Background(), &SendRequest{ChannelIds: []uint{ch.ID}, Content: "hello", Uid: "u1", Role: "admin"})
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, resp.Success)
	assert.DeepEqual(t, 1, resp.Results[0].RetryCount)
	assert.DeepEqual(t, int32(2), fake.calls.Load())

	lg := sendLogByChannel(t, db, ch.ID)
	assert.DeepEqual(t, models.SendStatusSuccess, lg.Status)
	assert.DeepEqual(t, 1, lg.RetryCount)
}

// TestDispatcherNoRetryOnClientError 同步路径：4xx 直接失败不重试
func TestDispatcherNoRetryOnClientError(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test", failTimes: 100, failCode: 400, failErr: errors.New("bad")}
	adapter.RegisterChannelAdapter("engine_test", fake)
	d := NewChannelDispatcher(repository.Default)
	ch := mustChannel(t, db, "目标", "engine_test", `{}`)

	resp, err := d.Dispatch(context.Background(), &SendRequest{ChannelIds: []uint{ch.ID}, Content: "hello", Uid: "u1", Role: "admin"})
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, resp.Failed)
	assert.DeepEqual(t, 0, resp.Results[0].RetryCount)
	assert.DeepEqual(t, int32(1), fake.calls.Load())
}

// TestParseRateLimitPerMin 限流配置解析
func TestParseRateLimitPerMin(t *testing.T) {
	assert.DeepEqual(t, 0, parseRateLimitPerMin(""))
	assert.DeepEqual(t, 0, parseRateLimitPerMin(`{}`))
	assert.DeepEqual(t, 30, parseRateLimitPerMin(`{"rate_limit_per_min":30}`))
	assert.DeepEqual(t, 0, parseRateLimitPerMin(`not-json`))
}

// rendezvousAdapter 并发度探针：每次 Send 投一个名额后等待放行（2s 超时兜底），
// 统计最大同时在飞数。串行投递时 maxSeen 恒为 1。
type rendezvousAdapter struct {
	typeName string
	tokens   chan struct{}
	release  chan struct{}
	mu       sync.Mutex
	inflight int
	maxSeen  int
}

func (f *rendezvousAdapter) Type() string { return f.typeName }

func (f *rendezvousAdapter) ValidateConfig(config map[string]interface{}) error { return nil }

func (f *rendezvousAdapter) Send(ctx context.Context, channel adapter.ChannelView, content string, msgType string) (*adapter.ChannelSendResult, error) {
	f.mu.Lock()
	f.inflight++
	if f.inflight > f.maxSeen {
		f.maxSeen = f.inflight
	}
	f.mu.Unlock()
	f.tokens <- struct{}{}
	select {
	case <-f.release:
	case <-time.After(2 * time.Second):
	}
	f.mu.Lock()
	f.inflight--
	f.mu.Unlock()
	return &adapter.ChannelSendResult{StatusCode: 200}, nil
}

func (f *rendezvousAdapter) maxInFlight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxSeen
}

// TestOutboxTickConcurrentDelivery Tick 并发投递已认领行：4 行同时在飞后才放行
// （串行回退会让 maxInFlight 停在 1，测试必红）
func TestOutboxTickConcurrentDelivery(t *testing.T) {
	db := setupOutboxFixture(t)
	const n = 4
	fake := &rendezvousAdapter{
		typeName: "engine_test_concurrent",
		tokens:   make(chan struct{}, n),
		release:  make(chan struct{}),
	}
	adapter.RegisterChannelAdapter("engine_test_concurrent", fake)
	go func() {
		for i := 0; i < n; i++ {
			<-fake.tokens
		}
		close(fake.release)
	}()

	worker := newTestWorker(db)
	ctx := context.Background()
	for i := 0; i < n; i++ {
		ch := mustChannel(t, db, fmt.Sprintf("目标%d", i), "engine_test_concurrent", `{}`)
		_, _, err := worker.Enqueue(ctx, []uint{ch.ID}, "hello", "", 0, "u1", "", "", 0)
		assert.Nil(t, err)
	}
	worker.Tick(ctx)
	assert.DeepEqual(t, n, fake.maxInFlight())
}

// panicAdapter Send 必 panic：毒丸行收编语义验证用
type panicAdapter struct{ typeName string }

func (f *panicAdapter) Type() string { return f.typeName }

func (f *panicAdapter) ValidateConfig(config map[string]interface{}) error { return nil }

func (f *panicAdapter) Send(ctx context.Context, channel adapter.ChannelView, content string, msgType string) (*adapter.ChannelSendResult, error) {
	panic("boom: adapter bug")
}

// TestOutboxDeliverPanicIsolation 单行 panic 不炸 worker、不牵连他行：
// 毒丸行就地终态失败（不经 stale 回收无限循环），同批好行照常成功。
// 串行版此处 panic 会直接炸掉 Tick goroutine（worker 一死异步投递停摆到重启）。
func TestOutboxDeliverPanicIsolation(t *testing.T) {
	db := setupOutboxFixture(t)
	adapter.RegisterChannelAdapter("engine_test_poison", &panicAdapter{typeName: "engine_test_poison"})
	good := &fakeChannelAdapter{typeName: "engine_test_isolated"}
	adapter.RegisterChannelAdapter("engine_test_isolated", good)

	worker := newTestWorker(db)
	ctx := context.Background()

	poisonCh := mustChannel(t, db, "毒丸", "engine_test_poison", `{}`)
	okCh := mustChannel(t, db, "好通道", "engine_test_isolated", `{}`)
	_, _, err := worker.Enqueue(ctx, []uint{poisonCh.ID, okCh.ID}, "hello", "", 0, "u1", "", "", 0)
	assert.Nil(t, err)

	worker.Tick(ctx)

	poison := sendLogByChannel(t, db, poisonCh.ID)
	assert.DeepEqual(t, models.SendStatusFailed, poison.Status)
	// concurrency#146 收编后经 fanout.WithOnItemError 落终态，文案
	// 「deliver failed: %v」+ PanicError 的 "panic: ..." 前缀
	assert.DeepEqual(t, true, strings.Contains(poison.ErrorMsg, "deliver failed: panic"))
	ok := sendLogByChannel(t, db, okCh.ID)
	assert.DeepEqual(t, models.SendStatusSuccess, ok.Status)
}

// TestOutboxEnqueueFillsChannelNames Enqueue 批量载入通道名：每行带通道名
// （发送历史按名可查；此前逐行 FindById 的 N+1 已收敛为单查询）
func TestOutboxEnqueueFillsChannelNames(t *testing.T) {
	db := setupOutboxFixture(t)
	adapter.RegisterChannelAdapter("engine_test_names", &fakeChannelAdapter{typeName: "engine_test_names"})

	worker := newTestWorker(db)
	ctx := context.Background()
	chA := mustChannel(t, db, "通道A", "engine_test_names", `{}`)
	chB := mustChannel(t, db, "通道B", "engine_test_names", `{}`)
	_, _, err := worker.Enqueue(ctx, []uint{chA.ID, chB.ID}, "hello", "", 0, "u1", "", "", 0)
	assert.Nil(t, err)

	var rows []models.SendLog
	assert.Nil(t, db.Where("channel_id IN ?", []uint{chA.ID, chB.ID}).Order("channel_id").Find(&rows).Error)
	assert.DeepEqual(t, 2, len(rows))
	assert.DeepEqual(t, "通道A", rows[0].ChannelName)
	assert.DeepEqual(t, "通道B", rows[1].ChannelName)
}
