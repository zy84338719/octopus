package webhook_test

import (
	"context"
	"testing"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/webhook"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestIngestSnapshot_InvalidationOnChannelChange 钉住快照失效语义：
// 接入通道创建后若不失效快照，最长 ingestCacheTTL 内按 token 定位不到
// （create 后立刻测试推送吃 invalid token）——InvalidateIngestSnapshot 必须即时生效。
func TestIngestSnapshot_InvalidationOnChannelChange(t *testing.T) {
	_, _ = testdb.Setup(t)
	t.Cleanup(func() {
		repository.Default = nil
		webhook.InvalidateIngestSnapshot()
	})
	webhook.InvalidateIngestSnapshot()

	ctx := context.Background()
	svc := webhook.NewWebhookService()
	payload := []byte(`{"status":"firing","alerts":[{"status":"firing","labels":{"alertname":"Snap","instance":"h1"}}],"groupKey":"g1"}`)
	token := "snap-token-1"

	// 1. 通道不存在 → invalid token（顺带预热快照）
	ok, msg, _, _ := svc.SendToAlertChannel(ctx, &webhook.AlertChannelRequest{Token: token, RawBody: payload})
	if ok || msg != "invalid token" {
		t.Fatalf("创建前应 invalid token，got ok=%v msg=%q", ok, msg)
	}

	// 2. 建通道（不经 channel service——本测试只钉快照语义；service 接线由 E2E 覆盖）
	ch := &models.Channel{
		Name: "snap-ingest", Type: "prometheus", Status: 1,
		Config: `{"token":"snap-token-1","target_channel_ids":[]}`,
	}
	if err := repository.Default.Channel.Create(ctx, ch); err != nil {
		t.Fatal(err)
	}

	// 3. 快照未失效 → 仍定位不到（复现缺陷）
	ok, msg, _, _ = svc.SendToAlertChannel(ctx, &webhook.AlertChannelRequest{Token: token, RawBody: payload})
	if ok || msg != "invalid token" {
		t.Fatalf("快照未失效时应仍 invalid token（缓存陈旧），got ok=%v msg=%q", ok, msg)
	}

	// 4. 失效快照 → 立即可用（定位放行——投递细节由 routing_e2e 覆盖；
	// 本夹具无目标通道，msg 会是下游发送类提示，只要不是 invalid token 即证明定位生效）
	webhook.InvalidateIngestSnapshot()
	ok, msg, _, _ = svc.SendToAlertChannel(ctx, &webhook.AlertChannelRequest{Token: token, RawBody: payload})
	if msg == "invalid token" {
		t.Fatalf("失效后应放行定位，got ok=%v msg=%q", ok, msg)
	}
}
