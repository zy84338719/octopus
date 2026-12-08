package webhook

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zy84338719/octopus/internal/engine"
)

// zcode hook 推送的真实 payload 结构（见 ~/.zcode/hooks/octopus-notify.sh）
const zcodeStopPayload = `{
  "source": "agent",
  "agent": "zcode",
  "event": "task_complete",
  "session_id": "sess_abc123",
  "message": "已完成 octopus agent 通道对接",
  "project": "/Users/zhangyi/my_project/octopus",
  "project_name": "octopus",
  "branch": "main"
}`

const zcodePermissionPayload = `{
  "source": "agent",
  "agent": "zcode",
  "event": "permission_request",
  "tool_name": "Bash",
  "message": "工具: Bash"
}`

func parseAgentRaw(t *testing.T, raw string) *AgentMessage {
	t.Helper()
	var payload AgentNotifyPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !payload.IsAgentNotifyPayload() {
		t.Fatalf("payload should be recognized as agent notify: %+v", payload)
	}
	return ParseAgentPayload(&payload)
}

func TestParseAgentPayload_Stop(t *testing.T) {
	msg := parseAgentRaw(t, zcodeStopPayload)

	if msg.Agent != "zcode" || msg.Event != "task_complete" || msg.Source != "agent" {
		t.Fatalf("agent/event/source wrong: %q/%q/%q", msg.Agent, msg.Event, msg.Source)
	}
	if msg.EventText != "任务完成，等待你的指示" {
		t.Fatalf("eventText wrong: %q", msg.EventText)
	}
	if msg.SessionID != "sess_abc123" {
		t.Fatalf("sessionId wrong: %q", msg.SessionID)
	}
	// 未传 title 时按 平台+事件 兜底
	if msg.Title != "zcode 任务完成，等待你的指示" {
		t.Fatalf("title fallback wrong: %q", msg.Title)
	}
	// project_name 缺省从 project 路径推断
	if msg.ProjectName != "octopus" {
		t.Fatalf("projectName wrong: %q", msg.ProjectName)
	}
	if msg.Branch != "main" {
		t.Fatalf("branch wrong: %q", msg.Branch)
	}
}

func TestParseAgentPayload_PermissionRequest(t *testing.T) {
	msg := parseAgentRaw(t, zcodePermissionPayload)

	if msg.Event != "permission_request" || msg.EventText != "请求权限确认" {
		t.Fatalf("event/eventText wrong: %q/%q", msg.Event, msg.EventText)
	}
	// hook 已把工具名拼进 message
	if !strings.Contains(msg.Message, "Bash") {
		t.Fatalf("message should contain tool name: %q", msg.Message)
	}
}

// cc 的 Notification 事件（权限请求/等待输入的通知）payload
const ccNotificationPayload = `{
  "source": "agent",
  "agent": "cc",
  "event": "notification",
  "session_id": "sess_cc_1",
  "message": "Claude needs your permission to use Bash"
}`

func TestParseAgentPayload_Notification(t *testing.T) {
	msg := parseAgentRaw(t, ccNotificationPayload)
	if msg.EventText != "需要你关注" {
		t.Fatalf("eventText wrong: %q", msg.EventText)
	}
	if msg.Title != "cc 需要你关注" {
		t.Fatalf("title fallback wrong: %q", msg.Title)
	}
}

func TestAgentNotifyPayload_RejectNonAgent(t *testing.T) {
	var payload AgentNotifyPayload
	if err := json.Unmarshal([]byte(`{"source":"zeus-task","event":"task_failed"}`), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.IsAgentNotifyPayload() {
		t.Fatal("non-agent payload should be rejected")
	}
	payload.Agent = "zcode"
	if payload.IsAgentNotifyPayload() {
		t.Fatal("missing source=agent should be rejected")
	}
}

func TestAgentToVariables_ExtraMerge(t *testing.T) {
	msg := parseAgentRaw(t, zcodeStopPayload)
	vars := msg.ToVariables()

	for _, key := range []string{"source", "agent", "event", "eventText", "title", "message",
		"sessionId", "project", "projectName", "branch", "model"} {
		if _, ok := vars[key]; !ok {
			t.Fatalf("missing variable %q", key)
		}
	}
	if vars["projectName"] != "octopus" || vars["eventText"] != "任务完成，等待你的指示" {
		t.Fatalf("variable values wrong: %v", vars)
	}

	// extra 字段透出为变量，但重名时标准变量优先
	msg.Extra = map[string]string{"customField": "v1", "agent": "override"}
	vars = msg.ToVariables()
	if vars["customField"] != "v1" {
		t.Fatalf("extra variable missing: %v", vars)
	}
	if vars["agent"] != "zcode" {
		t.Fatalf("standard variable should win over extra: %q", vars["agent"])
	}
}

func TestRenderTemplate_Agent(t *testing.T) {
	msg := parseAgentRaw(t, zcodeStopPayload)
	content, err := engine.NewTemplateRenderer().Render(GetDefaultTemplate("agent"), msg.ToVariables())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{"🤖 zcode 任务完成，等待你的指示", "已完成 octopus agent 通道对接", "项目: octopus", "分支: main"} {
		if !strings.Contains(content, want) {
			t.Fatalf("rendered content missing %q:\n%s", want, content)
		}
	}

	// 权限确认事件用 🔐 前缀，空字段不残留
	msg = parseAgentRaw(t, zcodePermissionPayload)
	content, err = engine.NewTemplateRenderer().Render(GetDefaultTemplate("agent"), msg.ToVariables())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(content, "🔐 zcode 请求权限确认") {
		t.Fatalf("permission render wrong:\n%s", content)
	}
	if strings.Contains(content, "项目:") || strings.Contains(content, "分支:") {
		t.Fatalf("empty fields should be omitted:\n%s", content)
	}
}
