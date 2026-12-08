package webhook_test

// 告警接入通道异步投递（outbox）端到端测试：
// SendToAlertChannel(Async) → 渲染后落 pending 立即返回 → outbox worker tick 投递到目标通道。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/webhook"
)

// setupAsyncFixture 在 agent fixture 基础上装配 outbox worker（目标通道改为可编程假 HTTP 端点）
func setupAsyncFixture(t *testing.T, targetStatus *atomic.Int32) (*webhook.WebhookService, *capturedRequest, *gorm.DB, *engine.OutboxWorker) {
	t.Helper()

	adapter.InitChannelAdapters()

	svc_, captured, db := setupAgentFixture(t)

	// 可控状态的目标通道：targetStatus 非 200 时目标返回错误，验证重试路径。
	// 请求体同样记入 captured（fixture 里旧端点已被本端点替换，不再接收流量）。
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		captured.set(string(b), r.Header)
		if status := targetStatus.Load(); status != http.StatusOK {
			w.WriteHeader(int(status))
			w.Write([]byte(`{"error":"down"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(targetSrv.Close)

	var targetChannel models.Channel
	assert.Nil(t, db.Where("type = ?", "webhook").First(&targetChannel).Error)
	assert.Nil(t, db.Model(&targetChannel).Update("config",
		`{"webhook_url":"`+targetSrv.URL+`"}`).Error)

	webhook.InvalidateIngestSnapshot()
	worker := engine.NewOutboxWorker(repository.Default)
	worker.Interval = time.Hour // 测试直接调 tick，不跑主循环
	engine.DefaultOutbox = worker

	return svc_, captured, db, worker
}

func TestAlertChannelAsyncDeliver(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusOK)
	svc_, captured, db, worker := setupAsyncFixture(t, &status)

	// 异步入队：立即返回，此时目标通道还没收到请求
	ok, msg, queued, err := svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(`{"source":"agent","agent":"zcode","event":"task_complete","message":"async e2e"}`),
		Token:   "agent-e2e-token",
		Async:   true,
	})
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, "ok", msg)
	assert.DeepEqual(t, 1, queued)
	assert.DeepEqual(t, "", captured.body)

	// worker tick 投递：pending 行变 success，目标通道收到渲染后的内容
	worker.Tick(t.Context())

	var lg models.SendLog
	assert.Nil(t, db.Where("status = ?", models.SendStatusSuccess).First(&lg).Error)
	assert.DeepEqual(t, int64(1), countRows(t, db))
	for _, want := range []string{"🤖 zcode 任务完成，等待你的指示", "async e2e"} {
		if !strings.Contains(captured.body, want) {
			t.Fatalf("target received content missing %q:\n%s", want, captured.body)
		}
	}
}

func TestAlertChannelAsyncIdempotency(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusOK)
	svc_, _, db, worker := setupAsyncFixture(t, &status)

	payload := `{"source":"agent","agent":"zcode","event":"task_complete","message":"idem e2e"}`

	ok, _, queued, err := svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(payload), Token: "agent-e2e-token", Async: true, IdempotencyKey: "idem-async-1",
	})
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 1, queued)

	// worker 消费后再次以同键推送：应判重，不入队
	worker.Tick(t.Context())
	ok, _, queued, err = svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(payload), Token: "agent-e2e-token", Async: true, IdempotencyKey: "idem-async-1",
	})
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 0, queued)

	assert.DeepEqual(t, int64(1), countRows(t, db))
}

func TestAlertChannelAsyncRetryThenSuccess(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusBadGateway) // 目标先 502
	svc_, captured, db, worker := setupAsyncFixture(t, &status)

	ok, _, _, err := svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(`{"source":"agent","agent":"zcode","event":"task_complete","message":"retry e2e"}`),
		Token:   "agent-e2e-token",
		Async:   true,
	})
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	// 第一次 tick：目标 502 可重试 → pending + retry_count=1
	worker.Tick(t.Context())
	var lg models.SendLog
	assert.Nil(t, db.Where("channel_id = ?", targetChannelId(t, db)).First(&lg).Error)
	assert.DeepEqual(t, models.SendStatusPending, lg.Status)
	assert.DeepEqual(t, 1, lg.RetryCount)

	// 目标恢复 + next_retry_at 拨到过去 → 第二次 tick 成功
	status.Store(http.StatusOK)
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id = ?", lg.ID).
		Update("next_retry_at", time.Now().Add(-time.Minute)).Error)
	worker.Tick(t.Context())

	assert.Nil(t, db.Where("id = ?", lg.ID).First(&lg).Error)
	assert.DeepEqual(t, models.SendStatusSuccess, lg.Status)
	if !strings.Contains(captured.body, "retry e2e") {
		t.Fatalf("target received content missing %q:\n%s", "retry e2e", captured.body)
	}
}

// ---- 辅助 ----

func targetChannelId(t *testing.T, db *gorm.DB) uint {
	t.Helper()
	var ch models.Channel
	assert.Nil(t, db.Where("type = ?", "webhook").First(&ch).Error)
	return ch.ID
}

func countRows(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	assert.Nil(t, db.Model(&models.SendLog{}).Count(&count).Error)
	return count
}
