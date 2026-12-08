package webhook_test

// P2 agent 会话状态机端到端测试：
// agent 事件聚合进会话（状态/优先级/待确认标记）+ 通知附带 IM 指令提示行 + 指令确认后停止提醒。

import (
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/internal/service/agentcmd"
	"github.com/zy84338719/octopus/internal/service/webhook"
)

// repo 测试直连会话仓储（走同一容器实现）
func repo(t *testing.T, db *gorm.DB) repository.AgentSessionRepository {
	t.Helper()
	return repomysql.NewAgentSessionRepo(db)
}

const permissionPayload = `{
	"source":"agent","agent":"zcode","event":"permission_request",
	"session_id":"sess-p2-1","message":"需要执行 rm -rf /tmp/build",
	"project":"/home/work/octopus","branch":"main","model":"glm-5.3"
}`

func postAgentBody(t *testing.T, svc_ *webhook.WebhookService, body string) (bool, string, int, error) {
	t.Helper()
	return svc_.SendToAlertChannel(t.Context(), &webhook.AlertChannelRequest{
		RawBody: []byte(body),
		Token:   "agent-e2e-token",
		Async:   true,
	})
}

// setupSessionFixture 用最小 fixture（agent 通道 → 原 captured 目标）测会话
func setupSessionFixture(t *testing.T) (*webhook.WebhookService, *capturedRequest, *gorm.DB) {
	t.Helper()
	svc_, captured, db := setupAgentFixture(t)
	engine.DefaultOutbox = engine.NewOutboxWorker(repository.Default)
	webhook.InvalidateIngestSnapshot()
	return svc_, captured, db
}

func flushOutbox(t *testing.T) {
	t.Helper()
	if worker := engine.DefaultOutbox; worker != nil {
		worker.Tick(t.Context())
		worker.Tick(t.Context())
	}
}

func TestAgentSession_StateMachineAndHint(t *testing.T) {
	svc_, captured, db := setupSessionFixture(t)

	// permission_request：建会话 waiting_permission + urgent + 提示行
	ok, _, _, err := postAgentBody(t, svc_, permissionPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	sess, err := repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	assert.Nil(t, err)
	if sess == nil {
		t.Fatalf("expected session created")
	}
	assert.DeepEqual(t, models.AgentSessionWaitingPermission, sess.State)
	assert.DeepEqual(t, models.PriorityUrgent, sess.Priority)
	assert.DeepEqual(t, true, sess.ReminderWorthy)

	flushOutbox(t)
	if !strings.Contains(captured.body, "ok "+uintStr(sess.ID)) {
		t.Fatalf("expected ack hint in notification:\n%s", captured.body)
	}

	// task_complete：状态迁移回 running，待确认标记清除
	ok, _, _, err = postAgentBody(t, svc_, `{"source":"agent","agent":"zcode","event":"task_complete","session_id":"sess-p2-1","message":"done"}`)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	sess, _ = repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	assert.DeepEqual(t, models.AgentSessionRunning, sess.State)
	assert.DeepEqual(t, false, sess.ReminderWorthy)
	assert.DeepEqual(t, models.PriorityInfo, sess.Priority)
}

// TestAgentSession_AckStopsReminder IM 指令确认：ok 更新会话；deny 带原因终结
func TestAgentSession_AckStopsReminder(t *testing.T) {
	svc_, _, db := setupSessionFixture(t)

	ok, _, _, err := postAgentBody(t, svc_, permissionPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	sess, _ := repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	if sess == nil {
		t.Fatalf("expected session created")
	}

	// IM 指令确认（由 bot 管理器注入的同一入口）
	handled, reply := agentcmd.Handle(t.Context(), repository.Default, "zhangyi", "ok "+uintStr(sess.ID))
	assert.DeepEqual(t, true, handled)
	if !strings.Contains(reply, "已确认") {
		t.Fatalf("expected ack reply, got %q", reply)
	}

	sess, _ = repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	assert.DeepEqual(t, models.AgentSessionRunning, sess.State)
	assert.DeepEqual(t, "zhangyi", sess.AckedBy)
	if sess.AckedAt == nil {
		t.Fatalf("expected acked_at set")
	}

	// deny 流程：新权限请求 → deny 带原因 → 终态
	ok, _, _, err = postAgentBody(t, svc_, permissionPayload)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)
	sess, _ = repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	handled, reply = agentcmd.Handle(t.Context(), repository.Default, "zhangyi", "deny "+uintStr(sess.ID)+" 风险太高")
	assert.DeepEqual(t, true, handled)
	if !strings.Contains(reply, "风险太高") {
		t.Fatalf("expected deny reason in reply, got %q", reply)
	}
	sess, _ = repo(t, db).FindBySessionId(t.Context(), "sess-p2-1")
	assert.DeepEqual(t, models.AgentSessionDone, sess.State)
	assert.DeepEqual(t, "风险太高", sess.AckReason)
}

// TestAgentCmd_NonCommand 非指令消息不接管（交回自动回复模板流程）
func TestAgentCmd_NonCommand(t *testing.T) {
	_, _, _ = setupSessionFixture(t)

	handled, _ := agentcmd.Handle(t.Context(), repository.Default, "u1", "大家好")
	assert.DeepEqual(t, false, handled)
	handled, reply := agentcmd.Handle(t.Context(), repository.Default, "u1", "ok")
	assert.DeepEqual(t, true, handled)
	if !strings.Contains(reply, "用法") {
		t.Fatalf("expected usage reply, got %q", reply)
	}
	handled, reply = agentcmd.Handle(t.Context(), repository.Default, "u1", "ok 999")
	assert.DeepEqual(t, true, handled)
	if !strings.Contains(reply, "未找到") {
		t.Fatalf("expected not-found reply, got %q", reply)
	}
}
