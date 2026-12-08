package webhook_test

// P3① 订阅偏好解析测试：规则 actions.subscribers → 按人偏好解析为通道集合；
// 免打扰窗口（含跨午夜）、来源过滤、urgent 直达、停用跳过。

import (
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"github.com/oekit/gormx/datatypes"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/webhook"
)

// setupSubscriberFixture 在规则 fixture 基础上预置订阅人与两个订阅目标通道
func setupSubscriberFixture(t *testing.T, mutate func(s *models.Subscriber)) (*models.Subscriber, *gorm.DB) {
	t.Helper()

	_, _, db, ids := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Source: "prometheus"},
			Actions: []models.RuleAction{{Subscribers: []string{"sub-user-1"}}},
		}}
	})

	sub := &models.Subscriber{
		Uid:         "sub-user-1",
		TeamId:      "sub-user-1",
		DisplayName: "测试订阅人",
		Enabled:     true,
	}
	sub.Channels = datatypes.JSONSlice[uint](ids) // 两个规则目标通道
	sub.Sources = nil                             // 全部来源
	if mutate != nil {
		mutate(sub)
	}
	assert.Nil(t, db.Create(sub).Error)
	return sub, db
}

func TestSubscriber_ResolutionBasic(t *testing.T) {
	sub, _ := setupSubscriberFixture(t, nil)

	now := time.Now()
	channels := webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "normal", now)
	assert.DeepEqual(t, []uint(sub.Channels), channels)
}

// TestSubscriber_QuietWindowSkipsNormal 免打扰窗口内 normal 被跳过，urgent 直达
func TestSubscriber_QuietWindowSkipsNormal(t *testing.T) {
	// 窗口覆盖全天：00:00-24:00 不合法（1440 越界被拒），用 00:01-23:59 近似全天
	sub, _ := setupSubscriberFixture(t, func(s *models.Subscriber) {
		start, end := 1, 1439
		s.QuietStartMin = &start
		s.QuietEndMin = &end
	})

	// noon 落在窗口内：normal 跳过 → 无通道
	noon := time.Date(2026, 9, 16, 12, 0, 0, 0, time.Local)
	channels := webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "normal", noon)
	assert.DeepEqual(t, 0, len(channels))

	// 同窗口 urgent 直达
	channels = webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "urgent", noon)
	assert.DeepEqual(t, []uint(sub.Channels), channels)
}

// TestSubscriber_QuietWindowMidnightWrap 跨午夜窗口（22:00→07:00）：白天放行、深夜跳过
func TestSubscriber_QuietWindowMidnightWrap(t *testing.T) {
	sub, _ := setupSubscriberFixture(t, func(s *models.Subscriber) {
		start, end := 22*60, 7*60
		s.QuietStartMin = &start
		s.QuietEndMin = &end
	})

	day := time.Date(2026, 9, 16, 12, 0, 0, 0, time.Local)
	channels := webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "normal", day)
	assert.DeepEqual(t, []uint(sub.Channels), channels)

	night := time.Date(2026, 9, 16, 23, 30, 0, 0, time.Local)
	channels = webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "normal", night)
	assert.DeepEqual(t, 0, len(channels))
}

// TestSubscriber_SourceFilter 来源过滤：未订阅的来源被跳过
func TestSubscriber_SourceFilter(t *testing.T) {
	sub, _ := setupSubscriberFixture(t, func(s *models.Subscriber) {
		s.Sources = datatypes.JSONSlice[string]{"agent"} // 只订 agent，prometheus 通知跳过
	})

	channels := webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "prometheus", "normal", time.Now())
	assert.DeepEqual(t, 0, len(channels))

	channels = webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1"}, nil, "agent", "normal", time.Now())
	assert.DeepEqual(t, []uint(sub.Channels), channels)
}

// TestSubscriber_DisabledAndUnknown 停用/未知订阅人跳过；直连通道保留并去重
func TestSubscriber_DisabledAndUnknown(t *testing.T) {
	sub, _ := setupSubscriberFixture(t, func(s *models.Subscriber) {
		s.Enabled = false
	})

	direct := []uint{77}
	channels := webhook.ResolveSubscribers(t.Context(), repository.Default, []string{"sub-user-1", "ghost"}, direct, "prometheus", "normal", time.Now())
	assert.DeepEqual(t, direct, channels)
	_ = sub
}

// TestRule_ActionWithSubscribers 规则 e2e：subscribers 动作经偏好解析投递到偏好通道
func TestRule_ActionWithSubscribers(t *testing.T) {
	svc_, capture, db, ids := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Source: "prometheus"},
			Actions: []models.RuleAction{{Subscribers: []string{"rule-sub-1"}}},
		}}
	})

	sub := &models.Subscriber{Uid: "rule-sub-1", Enabled: true}
	sub.Channels = datatypes.JSONSlice[uint](ids)
	assert.Nil(t, db.Create(sub).Error)

	ok, _, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 2, sent)
	flushOutbox(t)
	if capture.count("HighCPU") != 2 {
		t.Fatalf("expected delivery via subscriber preferences, got %d", capture.count("HighCPU"))
	}
}
