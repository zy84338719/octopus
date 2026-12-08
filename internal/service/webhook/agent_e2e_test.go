package webhook_test

// agent 接入通道服务级端到端测试：
// token 定位通道 → 解析 agent payload → 渲染 → ChannelDispatcher 扇出到 httptest 假目标通道。

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"gorm.io/gorm"

	"github.com/oekit/pkg/urlguard"
	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/webhook"
	"github.com/zy84338719/octopus/internal/testdb"
)

type capturedRequest struct {
	mu     sync.Mutex
	body   string
	header http.Header
}

func (c *capturedRequest) set(body string, header http.Header) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.body = body
	c.header = header
}

// setupAgentFixture 建临时 sqlite + 目标通道 + agent 接入通道，返回测试用例环境
func setupAgentFixture(t *testing.T) (*webhook.WebhookService, *capturedRequest, *gorm.DB) {
	t.Helper()

	adapter.InitChannelAdapters()
	// 限流桶按通道 ID 进程级共享，跨用例复位（各用例 sqlite 自增 ID 相同会复用同一限流桶）
	engine.ResetChannelLimiters()

	db, _ := testdb.Setup(t)
	origDispatcher := engine.DefaultDispatcher
	engine.DefaultDispatcher = engine.NewChannelDispatcher(repository.Default)
	t.Cleanup(func() { engine.DefaultDispatcher = origDispatcher })

	// 假目标通道：记录收到的请求体
	captured := &capturedRequest{}
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		captured.set(string(b), r.Header)
		w.WriteHeader(200)
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(targetSrv.Close)

	// 出站目标是 127.0.0.1（loopback，出站 SSRF 缺省阻断），测试期间放行内网
	g, gerr := urlguard.New(urlguard.WithAllowPrivate())
	assert.Nil(t, gerr)
	t.Cleanup(infra.SetOutboundGuardForTest(g))

	target := &models.Channel{
		Name:   "测试目标通道",
		Type:   "webhook",
		Config: `{"webhook_url":"` + targetSrv.URL + `"}`,
		Status: 1,
	}
	assert.Nil(t, db.Create(target).Error)

	agentCh := &models.Channel{
		Name:   "测试智能体接入",
		Type:   "agent",
		Config: `{"token":"agent-e2e-token","target_channel_ids":[` + uintStr(target.ID) + `]}`,
		Status: 1,
	}
	assert.Nil(t, db.Create(agentCh).Error)

	return webhook.NewWebhookService(), captured, db
}

func uintStr(v uint) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func postAgent(t *testing.T, svc_ *webhook.WebhookService, token, body string) (bool, string, int, error) {
	t.Helper()
	return svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(body),
		Token:   token,
	})
}

func TestAgentIngest_EndToEnd(t *testing.T) {
	svc_, captured, db := setupAgentFixture(t)

	ok, msg, sent, err := postAgent(t, svc_, "agent-e2e-token", `{
		"source": "agent",
		"agent": "zcode",
		"event": "task_complete",
		"session_id": "sess_e2e",
		"message": "端到端测试消息",
		"project": "/tmp/octopus"
	}`)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	assert.DeepEqual(t, "ok", msg)
	if sent != 1 {
		var logs []*models.SendLog
		db.Order("id desc").Limit(5).Find(&logs)
		for _, lg := range logs {
			t.Logf("send_log: channel=%d status=%s error=%q", lg.ChannelId, lg.Status, lg.ErrorMsg)
		}
		t.Fatalf("expected 1 success, got %d", sent)
	}

	// 目标通道收到按默认模板渲染的内容
	for _, want := range []string{"🤖 zcode 任务完成，等待你的指示", "端到端测试消息", "项目: octopus"} {
		if !strings.Contains(captured.body, want) {
			t.Fatalf("target received content missing %q:\n%s", want, captured.body)
		}
	}
	assert.DeepEqual(t, "application/json", captured.header.Get("Content-Type"))
}

func TestAgentIngest_RejectsBadPayload(t *testing.T) {
	svc_, captured, _ := setupAgentFixture(t)

	// 非 agent 信封的 payload 应被拒
	ok, _, _, err := postAgent(t, svc_, "agent-e2e-token", `{"source":"zeus-task","event":"task_failed"}`)
	assert.Nil(t, err)
	assert.DeepEqual(t, false, ok)
	assert.DeepEqual(t, "", captured.body)

	// 错误 token 找不到通道
	ok, _, _, err = postAgent(t, svc_, "wrong-token", `{"source":"agent","agent":"zcode"}`)
	assert.Nil(t, err)
	assert.DeepEqual(t, false, ok)
	assert.DeepEqual(t, "", captured.body)
}
