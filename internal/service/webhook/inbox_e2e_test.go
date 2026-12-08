package webhook_test

// P3.3 收件箱留痕测试：实际投递的通知按事件写入通道归属人的 inbox；
// 被静默/去重抑制的通知不写（收件箱是通知流，不是审计日志）。

import (
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
)

func TestInbox_WriteOnDelivery(t *testing.T) {
	svc_, _, db, _ := setupRuleFixture(t, nil)

	// agent permission_request：urgent + 会话引用
	ok, _, _, err := postAgentBody(t, svc_, permissionPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	var item models.InboxItem
	assert.Nil(t, db.Where("source = ?", "agent").First(&item).Error)
	assert.DeepEqual(t, models.PriorityUrgent, item.Priority)
	assert.DeepEqual(t, "sess-p2-1", item.Ref)
	assert.DeepEqual(t, "🔐 zcode 请求权限确认", firstLineStr(item.Content))
	if item.ReadAt != nil {
		t.Fatalf("new inbox item should be unread")
	}

	// prometheus 告警：normal 优先级 + 指纹引用（用全新变量，避免 GORM 把旧行字段当查询条件）
	ok, _, _, err = postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	var promItem models.InboxItem
	assert.Nil(t, db.Where("source = ?", "prometheus").First(&promItem).Error)
	assert.DeepEqual(t, models.PriorityNormal, promItem.Priority)
	assert.DeepEqual(t, "fp-001", promItem.Ref)
	assert.DeepEqual(t, "HighCPU", promItem.Title)
}

// TestInbox_SuppressedNotWritten 被静默抑制的通知不进收件箱
func TestInbox_SuppressedNotWritten(t *testing.T) {
	svc_, _, db, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match: models.RuleMatch{Source: "prometheus"},
			Silence: []models.RuleSilence{
				{Match: map[string]string{"alertname": "HighCPU"}},
			},
			Actions: []models.RuleAction{{Channels: ids[:1]}},
		}}
	})

	ok, _, _, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	var count int64
	assert.Nil(t, db.Model(&models.InboxItem{}).Where("source = ?", "prometheus").Count(&count).Error)
	assert.DeepEqual(t, int64(0), count)
}

func firstLineStr(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
