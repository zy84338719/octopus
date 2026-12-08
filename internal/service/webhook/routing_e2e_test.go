package webhook_test

// P1 路由规则引擎端到端测试：
// routing_rules 匹配/动作条件/去重窗口/静默/变量增强/升级链建单 + 恢复关单 + 存量默认行为回归。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/webhook"
)

// multiCapture 多目标捕获（每个规则目标通道各一个 httptest server，按 URL 区分）
type multiCapture struct {
	mu     sync.Mutex
	bodies map[string]int // body → 收到次数
}

func (c *multiCapture) record(body string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bodies == nil {
		c.bodies = map[string]int{}
	}
	c.bodies[body]++
}

func (c *multiCapture) count(substr string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for body, cnt := range c.bodies {
		if strings.Contains(body, substr) {
			n += cnt
		}
	}
	return n
}

// setupRuleFixture 建临时 sqlite + 两个规则目标通道 + 带路由规则的 prometheus 接入通道。
// 规则通过 rulesBuilder 构建（拿到目标通道 ID 后才能引用）。返回目标通道 ID（按创建顺序）。
func setupRuleFixture(t *testing.T, rulesBuilder func(ids []uint) []models.RoutingRule) (*webhook.WebhookService, *multiCapture, *gorm.DB, []uint) {
	t.Helper()

	capture := &multiCapture{}
	servers := make([]*httptest.Server, 2)
	for i := range servers {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			buf := make([]byte, 8192)
			n, _ := r.Body.Read(buf)
			capture.record(string(buf[:n]))
			w.WriteHeader(200)
			w.Write([]byte(`{"ok":true}`))
		}))
		servers[i] = srv
		t.Cleanup(srv.Close)
	}

	_, _, db := setupAgentFixture(t) // 复用既有 fixture：sqlite + agent 接入通道 + 一个 webhook 目标通道

	// 异步投递需要 outbox worker（Async: true 的用例走 worker.Enqueue）
	engine.DefaultOutbox = engine.NewOutboxWorker(repository.Default)
	webhook.InvalidateIngestSnapshot()

	var ids []uint
	for i, srv := range servers {
		ch := &models.Channel{
			Name:   fmt.Sprintf("规则目标%d", i+1),
			Type:   "webhook",
			Config: `{"webhook_url":"` + srv.URL + `"}`,
			Status: 1,
		}
		assert.Nil(t, db.Create(ch).Error)
		ids = append(ids, ch.ID)
	}

	var rules []models.RoutingRule
	if rulesBuilder != nil {
		rules = rulesBuilder(ids)
	}
	rulesJSON, _ := json.Marshal(rules)
	var rulesPart string
	if len(rules) > 0 {
		rulesPart = `,"routing_rules":` + string(rulesJSON)
	}
	promCh := &models.Channel{
		Name:   "规则接入",
		Type:   "prometheus",
		Config: `{"token":"rule-e2e-token","target_channel_ids":[` + uintStr(ids[0]) + `]` + rulesPart + `}`,
		Status: 1,
	}
	assert.Nil(t, db.Create(promCh).Error)

	return webhook.NewWebhookService(), capture, db, ids
}

func postProm(t *testing.T, svc_ *webhook.WebhookService, token, body string) (bool, string, int, error) {
	t.Helper()
	return svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(body),
		Token:   token,
		Async:   true,
	})
}

const firingPayload = `{
	"version":"4","status":"firing",
	"commonLabels":{"severity":"critical","env":"cn-north"},
	"alerts":[{"status":"firing","fingerprint":"fp-001",
		"labels":{"alertname":"HighCPU","instance":"node-1","severity":"critical"},
		"annotations":{"description":"CPU 95%"}}]
}`

// TestRule_MatchAndActions 命中规则 → 按动作定向投递
func TestRule_MatchAndActions(t *testing.T) {
	svc_, capture, _, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Name: "critical 路由",
			Match: models.RuleMatch{
				Source:   "prometheus",
				Severity: []string{"critical"},
			},
			Actions: []models.RuleAction{{Channels: ids}},
		}}
	})

	ok, msg, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, "ok", msg)
	assert.DeepEqual(t, 2, sent)
	flushOutbox(t)
	if capture.count("HighCPU") != 2 {
		t.Fatalf("expected both rule targets to receive alert, got %d", capture.count("HighCPU"))
	}
}

// TestRule_ActionCondition 动作级 expr 条件：不满足的动作被跳过
func TestRule_ActionCondition(t *testing.T) {
	svc_, capture, _, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Name:  "分级路由",
			Match: models.RuleMatch{Source: "prometheus"},
			Actions: []models.RuleAction{
				{If: `severity == "critical"`, Channels: ids[:1]},
				{If: `severity == "warning"`, Channels: ids[1:]}, // critical 不会命中
			},
		}}
	})

	ok, _, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 1, sent)
	flushOutbox(t)
	if capture.count("HighCPU") != 1 {
		t.Fatalf("expected 1 delivery (warning action filtered), got %d", capture.count("HighCPU"))
	}
}

// TestRule_MatchNotHit 回退默认行为：规则未命中 → 走通道默认扇出
func TestRule_MatchNotHit(t *testing.T) {
	svc_, capture, _, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Severity: []string{"warning"}}, // firing 是 critical，不命中
			Actions: []models.RuleAction{{Channels: ids[:1]}},
		}}
	})

	// 通道默认 target_channel_ids = ids[0]（fixture 配置），默认行为应把消息发到那里
	ok, msg, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, "ok", msg)
	assert.DeepEqual(t, 1, sent)
	flushOutbox(t)
	if capture.count("HighCPU") != 1 {
		t.Fatalf("expected fallback default delivery, got %d", capture.count("HighCPU"))
	}
}

// TestRule_Enrich 变量增强：映射表改写变量后进入渲染与动作条件
func TestRule_Enrich(t *testing.T) {
	svc_, capture, _, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:  models.RuleMatch{Source: "prometheus"},
			Enrich: map[string]map[string]string{"env": {"cn-north": "北京机房"}},
			Actions: []models.RuleAction{
				{If: `env == "北京机房"`, Channels: ids[:1]}, // 增强后的值才能命中
			},
		}}
	})

	ok, _, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 1, sent)
	flushOutbox(t)
	if capture.count("HighCPU") != 1 {
		t.Fatalf("expected enriched delivery, got %d", capture.count("HighCPU"))
	}
}

// TestRule_Silence 静默：命中的通知直接丢弃
func TestRule_Silence(t *testing.T) {
	svc_, capture, _, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match: models.RuleMatch{Source: "prometheus"},
			Silence: []models.RuleSilence{
				{Match: map[string]string{"alertname": "HighCPU"}},
			},
			Actions: []models.RuleAction{{Channels: ids[:1]}},
		}}
	})

	ok, msg, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 0, sent)
	if !strings.Contains(msg, "silenced") {
		t.Fatalf("expected silenced message, got %q", msg)
	}
	if capture.count("HighCPU") != 0 {
		t.Fatalf("silenced alert should not be delivered")
	}
}

// TestRule_DedupWindow 去重窗口：窗口内同指纹只发一次；恢复关单后重新放行
func TestRule_DedupWindow(t *testing.T) {
	svc_, capture, db, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Source: "prometheus"},
			Dedup:   &models.RuleDedup{GroupBy: []string{"alertname", "instance"}, WindowSeconds: 300},
			Actions: []models.RuleAction{{Channels: ids[:1]}},
		}}
	})

	// 第一次：发出
	_, _, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, sent)

	// 第二次（窗口内）：抑制
	ok, msg, sent, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, 0, sent)
	if !strings.Contains(msg, "suppressed") {
		t.Fatalf("expected suppressed message, got %q", msg)
	}

	// 工单存在且计数 = 1
	var ticket models.AlertTicket
	assert.Nil(t, db.Where("source = ?", "prometheus").First(&ticket).Error)
	assert.DeepEqual(t, 1, ticket.SuppressedCount)
	assert.DeepEqual(t, models.AlertTicketStatusFiring, ticket.Status)

	// 恢复载荷：关单（resolved 通知本身仍按动作投递）
	resolved := strings.ReplaceAll(firingPayload, `"firing"`, `"resolved"`)
	ok, _, _, err = postProm(t, svc_, "rule-e2e-token", resolved)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	flushOutbox(t)
	assert.Nil(t, db.Where("source = ?", "prometheus").First(&ticket).Error)
	assert.DeepEqual(t, models.AlertTicketStatusResolved, ticket.Status)

	// 恢复后再 firing：重新放行（关单后窗口不再抑制）
	_, _, sent, err = postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, 1, sent)
	flushOutbox(t)
	// firing 首发一次 + resolved 一次 + 重发一次 = 3
	assert.DeepEqual(t, 3, capture.count("CPU 95%"))
}

// TestRule_EscalateTicket 升级链：建单带升级配置，worker 到期重发升级通道
func TestRule_EscalateTicket(t *testing.T) {
	svc_, capture, db, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Source: "prometheus"},
			Actions: []models.RuleAction{{Channels: ids[:1]}},
			Escalate: &models.RuleEscalate{
				AfterMinutes: 30,
				Channels:     ids[1:],
				MaxRepeats:   2,
			},
		}}
	})

	ok, _, _, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	// 工单已建，带升级配置
	var ticket models.AlertTicket
	assert.Nil(t, db.Where("status = ?", models.AlertTicketStatusFiring).First(&ticket).Error)
	assert.DeepEqual(t, 30, ticket.EscalateAfterMin)
	assert.DeepEqual(t, 2, ticket.EscalateMax)
	assert.DeepEqual(t, 0, ticket.EscalatedCount)

	// 拨到到期，跑两轮 outbox tick：第一轮建升级通知（pending），第二轮投递
	past := time.Now().Add(-31 * time.Minute)
	assert.Nil(t, db.Model(&ticket).Update("last_notified_at", past).Error)
	webhook.InvalidateIngestSnapshot()
	worker := engine.NewOutboxWorker(repository.Default)
	worker.Tick(t.Context())
	worker.Tick(t.Context())

	if capture.count("升级提醒") != 1 {
		t.Fatalf("expected escalation reminder, got %d", capture.count("升级提醒"))
	}
	assert.Nil(t, db.First(&ticket, ticket.ID).Error)
	assert.DeepEqual(t, 1, ticket.EscalatedCount)
}

// TestLegacy_PipelineUnchanged 存量通道（无 rules）行为不变：非本类型 payload 仍被拒（legacy 语义回归）
func TestLegacy_PipelineUnchanged(t *testing.T) {
	svc_, _, _, _ := setupRuleFixture(t, nil)
	ok, msg, _, err := postProm(t, svc_, "agent-e2e-token", firingPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, false, ok)
	assert.DeepEqual(t, "not an agent notify payload", msg)
}

// TestRule_ResolvedClosesEnrichedDedupTicket group_by 引用被 enrich 的键时，
// 恢复载荷指纹必须与 firing 侧同口径（enrich 后）——否则指纹对不上，
// 去重工单滞留 firing、升级链无限重发
func TestRule_ResolvedClosesEnrichedDedupTicket(t *testing.T) {
	svc_, _, db, _ := setupRuleFixture(t, func(ids []uint) []models.RoutingRule {
		return []models.RoutingRule{{
			Match:   models.RuleMatch{Source: "prometheus"},
			Enrich:  map[string]map[string]string{"env": {"cn-north": "北京机房"}},
			Dedup:   &models.RuleDedup{GroupBy: []string{"env"}, WindowSeconds: 300},
			Actions: []models.RuleAction{{Channels: ids[:1]}},
		}}
	})

	_, _, _, err := postProm(t, svc_, "rule-e2e-token", firingPayload)
	assert.Nil(t, err)
	var ticket models.AlertTicket
	assert.Nil(t, db.Where("status = ?", models.AlertTicketStatusFiring).First(&ticket).Error)

	resolved := strings.ReplaceAll(firingPayload, `"firing"`, `"resolved"`)
	_, _, _, err = postProm(t, svc_, "rule-e2e-token", resolved)
	assert.Nil(t, err)
	assert.Nil(t, db.First(&ticket, ticket.ID).Error)
	assert.DeepEqual(t, models.AlertTicketStatusResolved, ticket.Status)
}
