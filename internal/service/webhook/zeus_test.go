package webhook

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zy84338719/octopus/internal/engine"
)

// zeus task 服务推送的真实 payload 结构（见 zeus/task/internal/logic/task.go）
const zeusTaskFailedPayload = `{
  "source": "zeus-task",
  "event": "task_failed",
  "task": {"id": 42, "name": "每晚数据同步", "cron": "0 30 2 * * *", "url": "https://jobs.example.com/sync"},
  "run": {"id": 1001, "error": "dial tcp 10.0.0.8:443: connect refused", "httpStatus": 0, "durationMs": 3021}
}`

const zeusTriggerFailedPayload = `{
  "source": "zeus-task",
  "event": "task_trigger_failed",
  "task": {"id": 7, "consecutiveFailures": 3},
  "error": "cron: non-standard seconds field"
}`

func parseZeusRaw(t *testing.T, raw string) *ZeusMessage {
	t.Helper()
	var payload ZeusTaskPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return ParseZeusPayload(&payload)
}

func TestParseZeusPayload_TaskFailed(t *testing.T) {
	msg := parseZeusRaw(t, zeusTaskFailedPayload)

	if msg.Event != "task_failed" || msg.Source != "zeus-task" {
		t.Fatalf("event/source wrong: %q/%q", msg.Event, msg.Source)
	}
	if msg.TaskID != "42" || msg.TaskName != "每晚数据同步" || msg.TaskCron != "0 30 2 * * *" {
		t.Fatalf("task fields wrong: %+v", msg)
	}
	if msg.TaskURL != "https://jobs.example.com/sync" {
		t.Fatalf("taskUrl wrong: %q", msg.TaskURL)
	}
	if msg.RunID != "1001" {
		t.Fatalf("runId wrong: %q", msg.RunID)
	}
	if msg.Error != "dial tcp 10.0.0.8:443: connect refused" {
		t.Fatalf("error wrong: %q", msg.Error)
	}
	// 0 值不应渲染进模板变量
	if msg.HTTPStatus != "" || msg.DurationMs != "3021" {
		t.Fatalf("httpStatus/durationMs wrong: %q/%q", msg.HTTPStatus, msg.DurationMs)
	}
	if msg.ConsecutiveFailures != "" {
		t.Fatalf("consecutiveFailures should be empty: %q", msg.ConsecutiveFailures)
	}
	if !strings.Contains(msg.Title, "每晚数据同步") {
		t.Fatalf("title should contain task name: %q", msg.Title)
	}
}

func TestParseZeusPayload_TriggerFailed(t *testing.T) {
	msg := parseZeusRaw(t, zeusTriggerFailedPayload)

	if msg.Event != "task_trigger_failed" {
		t.Fatalf("event wrong: %q", msg.Event)
	}
	if msg.TaskID != "7" || msg.TaskName != "" {
		t.Fatalf("task fields wrong: %+v", msg)
	}
	if msg.ConsecutiveFailures != "3" {
		t.Fatalf("consecutiveFailures wrong: %q", msg.ConsecutiveFailures)
	}
	if msg.Error != "cron: non-standard seconds field" {
		t.Fatalf("top-level error should be picked up: %q", msg.Error)
	}
	if !strings.Contains(msg.Title, "连续触发失败") || !strings.Contains(msg.Title, "#7") {
		t.Fatalf("title should fall back to #id: %q", msg.Title)
	}
}

func TestZeusToVariables(t *testing.T) {
	msg := parseZeusRaw(t, zeusTaskFailedPayload)
	vars := msg.ToVariables()

	for _, key := range []string{"event", "source", "title", "taskId", "taskName", "taskCron",
		"taskUrl", "consecutiveFailures", "runId", "error", "httpStatus", "durationMs"} {
		if _, ok := vars[key]; !ok {
			t.Fatalf("missing variable %q", key)
		}
	}
	if vars["taskName"] != "每晚数据同步" || vars["runId"] != "1001" {
		t.Fatalf("variable values wrong: %v", vars)
	}
}

func TestRenderTemplate_Zeus(t *testing.T) {
	msg := parseZeusRaw(t, zeusTaskFailedPayload)
	content, err := engine.NewTemplateRenderer().Render(GetDefaultTemplate(msg.Source), msg.ToVariables())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{"Zeus 任务执行失败", "每晚数据同步", "dial tcp", "3021ms", "0 30 2 * * *"} {
		if !strings.Contains(content, want) {
			t.Fatalf("rendered content missing %q:\n%s", want, content)
		}
	}
	// httpStatus 为 0，不应出现空行残留的 "HTTP 状态:" 段
	if strings.Contains(content, "HTTP 状态") {
		t.Fatalf("zero httpStatus should be omitted:\n%s", content)
	}
}
