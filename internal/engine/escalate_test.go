package engine

import (
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"github.com/oekit/gormx/datatypes"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
)

// TestEscalateAlertTicket firing 工单到期 → 升级通道重发，限次后停止
func TestEscalateAlertTicket(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	target := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)

	past := time.Now().Add(-time.Hour)
	ticket := &models.AlertTicket{
		IngestChannelId:    target.ID,
		Fingerprint:        "fp-esc-1",
		Source:             "prometheus",
		Status:             models.AlertTicketStatusFiring,
		Title:              "HighCPU",
		LastMessage:        "🔴 HighCPU on node-1",
		FirstSeenAt:        past,
		LastNotifiedAt:     past,
		EscalateChannelIds: datatypes.JSONSlice[uint]{target.ID},
		EscalateAfterMin:   30,
		EscalateMax:        2,
	}
	assert.Nil(t, db.Create(ticket).Error)

	// 升级与投递各需一轮 tick：第一轮到期入队，第二轮投递
	runTicks := func(n int) {
		for i := 0; i < n; i++ {
			worker.Tick(t.Context())
		}
	}

	// 第一轮：到期 → 重发一次
	runTicks(2)
	assert.DeepEqual(t, int32(1), fake.calls.Load())
	assert.Nil(t, db.First(ticket, ticket.ID).Error)
	assert.DeepEqual(t, 1, ticket.EscalatedCount)
	if ticket.LastEscalatedAt == nil {
		t.Fatalf("expected last_escalated_at set")
	}

	// 未到期（刚升级过）：不再重发
	runTicks(2)
	assert.DeepEqual(t, int32(1), fake.calls.Load())

	// 再拨到到期 → 第二次；达到上限后停止
	assert.Nil(t, db.Model(ticket).Update("last_escalated_at", time.Now().Add(-31*time.Minute)).Error)
	runTicks(2)
	assert.DeepEqual(t, int32(2), fake.calls.Load())
	runTicks(2)
	assert.DeepEqual(t, int32(2), fake.calls.Load())

	// 重发内容带升级前缀与原始告警
	var lg models.SendLog
	assert.Nil(t, db.Where("channel_id = ?", target.ID).Order("id ASC").First(&lg).Error)
	if lg.Status != models.SendStatusSuccess {
		t.Fatalf("expected delivered escalation, got %s (%s)", lg.Status, lg.ErrorMsg)
	}
}

// TestEscalateAgentReminder 待确认会话到期 → 提醒重发（无升级通道时回原目标通道），ack 后停止
func TestEscalateAgentReminder(t *testing.T) {
	db := setupOutboxFixture(t)
	fake := &fakeChannelAdapter{typeName: "engine_test"}
	adapter.RegisterChannelAdapter("engine_test", fake)

	target := mustChannel(t, db, "目标", "engine_test", `{}`)
	worker := newTestWorker(db)

	past := time.Now().Add(-2 * time.Hour)
	sess := &models.AgentSession{
		SessionId:        "sess-remind-1",
		Agent:            "zcode",
		ProjectName:      "octopus",
		State:            models.AgentSessionWaitingPermission,
		ReminderWorthy:   true,
		Priority:         models.PriorityUrgent,
		LastEvent:        "permission_request",
		LastMessage:      "🔐 zcode 请求权限确认",
		LastEventAt:      past,
		TargetChannelIds: datatypes.JSONSlice[uint]{target.ID},
		EscalateAfterMin: 15,
		EscalateMax:      3,
	}
	assert.Nil(t, db.Create(sess).Error)

	runTicks := func(n int) {
		for i := 0; i < n; i++ {
			worker.Tick(t.Context())
		}
	}
	runTicks(2)
	assert.DeepEqual(t, int32(1), fake.calls.Load())
	assert.Nil(t, db.First(sess, sess.ID).Error)
	assert.DeepEqual(t, 1, sess.EscalatedCount)

	// ack 后不再提醒
	now := time.Now()
	sess.AckedBy = "zhangyi"
	sess.AckedAt = &now
	sess.ReminderWorthy = false
	assert.Nil(t, db.Save(sess).Error)
	runTicks(2)
	assert.DeepEqual(t, int32(1), fake.calls.Load())

	// 提醒内容：前缀 + 原消息 + 指令提示
	var lg models.SendLog
	assert.Nil(t, db.Where("channel_id = ?", target.ID).First(&lg).Error)
	for _, want := range []string{"升级提醒", "权限请求仍待确认", "🔐 zcode 请求权限确认", "ok "} {
		if !containsStr(lg.Payload, want) {
			t.Fatalf("reminder content missing %q:\n%s", want, lg.Payload)
		}
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOfStr(s, sub) >= 0)
}

func indexOfStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
