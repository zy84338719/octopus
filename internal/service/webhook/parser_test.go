package webhook

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zy84338719/octopus/internal/engine"
)

const alertmanagerPayload = `{
  "version": "4",
  "status": "firing",
  "receiver": "octopus",
  "groupKey": "{}:{alertname=\"HighCPU\"}",
  "externalURL": "http://alertmanager.example.com",
  "groupLabels": {"alertname": "HighCPU"},
  "commonLabels": {"alertname": "HighCPU", "severity": "critical", "instance": "node-1"},
  "commonAnnotations": {"summary": "CPU 使用率过高", "description": "节点 CPU 超过 90%"},
  "alerts": [
    {
      "status": "firing",
      "labels": {"alertname": "HighCPU", "severity": "critical", "instance": "node-1"},
      "annotations": {"summary": "CPU 使用率过高", "description": "节点 CPU 超过 90%"},
      "startsAt": "2026-09-02T02:00:00.000Z",
      "endsAt": "0001-01-01T00:00:00Z",
      "generatorURL": "http://prometheus.example.com/graph",
      "fingerprint": "abc123"
    },
    {
      "status": "resolved",
      "labels": {"alertname": "HighCPU", "severity": "critical", "instance": "node-2"},
      "annotations": {"summary": "CPU 使用率过高"},
      "startsAt": "2026-09-02T01:00:00.000Z",
      "endsAt": "2026-09-02T02:30:00.000Z",
      "generatorURL": "http://prometheus.example.com/graph",
      "fingerprint": "def456"
    }
  ]
}`

const grafanaPayload = `{
  "version": "1",
  "status": "firing",
  "title": "磁盘空间不足",
  "message": "磁盘使用率超过阈值",
  "state": "alerting",
  "orgId": 1,
  "alerts": [
    {
      "status": "firing",
      "labels": {"alertname": "DiskFull", "severity": "warning"},
      "annotations": {"summary": "磁盘将满"},
      "startsAt": "2026-09-02T03:00:00.000Z",
      "values": {"A": 92.5}
    }
  ]
}`

func TestParseWebhookPayload_Alertmanager(t *testing.T) {
	var p WebhookPayload
	if err := json.Unmarshal([]byte(alertmanagerPayload), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	msg := ParseWebhookPayload(&p)

	if msg.Source != "prometheus" {
		t.Fatalf("source should be prometheus, got %q", msg.Source)
	}
	if msg.AlertCount != 2 || msg.FiringCount != 1 || msg.ResolvedCount != 1 {
		t.Fatalf("counts wrong: total=%d firing=%d resolved=%d", msg.AlertCount, msg.FiringCount, msg.ResolvedCount)
	}
	if msg.Severity != "critical" {
		t.Fatalf("severity should come from commonLabels, got %q", msg.Severity)
	}
	if msg.Summary != "CPU 使用率过高" {
		t.Fatalf("summary wrong: %q", msg.Summary)
	}
	if msg.AlertName != "HighCPU" {
		t.Fatalf("alertName wrong: %q", msg.AlertName)
	}
	if msg.Title != "HighCPU" {
		t.Fatalf("title should fall back to alertName, got %q", msg.Title)
	}
	if !strings.Contains(msg.AlertDetails, "node-1") || !strings.Contains(msg.AlertDetails, "node-2") {
		t.Fatalf("alertDetails should contain both instances:\n%s", msg.AlertDetails)
	}
	// 开始时间应转为东八区（02:00 UTC → 10:00 CST）
	if !strings.Contains(msg.AlertDetails, "2026-09-02 10:00:00") {
		t.Fatalf("startsAt should be rendered in Asia/Shanghai:\n%s", msg.AlertDetails)
	}
	// resolved 告警应带恢复时间
	if !strings.Contains(msg.AlertDetails, "恢复: 2026-09-02 10:30:00") {
		t.Fatalf("resolved alert should include endsAt:\n%s", msg.AlertDetails)
	}

	vars := msg.ToVariables()
	if vars["severity"] != "critical" || vars["firingCount"] != "1" || vars["resolvedCount"] != "1" {
		t.Fatalf("variables wrong: %v", vars)
	}
}

func TestParseWebhookPayload_Grafana(t *testing.T) {
	var p WebhookPayload
	if err := json.Unmarshal([]byte(grafanaPayload), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	msg := ParseWebhookPayload(&p)

	if msg.Source != "grafana" {
		t.Fatalf("source should be grafana, got %q", msg.Source)
	}
	if msg.Title != "磁盘空间不足" {
		t.Fatalf("grafana title should be kept, got %q", msg.Title)
	}
	if msg.Message != "磁盘使用率超过阈值" || msg.State != "alerting" {
		t.Fatalf("grafana fields wrong: message=%q state=%q", msg.Message, msg.State)
	}
	if msg.Severity != "warning" {
		t.Fatalf("severity should fall back to first alert labels, got %q", msg.Severity)
	}
}

func TestToVariables_FirstAlertLabelsPromoted(t *testing.T) {
	var p WebhookPayload
	if err := json.Unmarshal([]byte(alertmanagerPayload), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	msg := ParseWebhookPayload(&p)

	vars := msg.ToVariables()
	// 首条告警的 labels 应提升为顶层变量，供模板 {{.instance}} 直接引用
	if vars["instance"] != "node-1" {
		t.Fatalf("first alert label 'instance' should be promoted, got %q", vars["instance"])
	}
	// 提升不得覆盖已命名的顶层字段
	if vars["alertname"] != "HighCPU" || vars["severity"] != "critical" {
		t.Fatalf("promoted labels must not override top-level fields: %v", vars)
	}
}

func TestRenderTemplate_UnknownVarIsEmpty(t *testing.T) {
	var p WebhookPayload
	if err := json.Unmarshal([]byte(alertmanagerPayload), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	msg := ParseWebhookPayload(&p)

	// 模板引用不存在的变量时应渲染为空串，而不是 <no value>
	out, err := engine.NewTemplateRenderer().Render("A={{.no_such_label}} B={{.instance}}", msg.ToVariables())
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if out != "A= B=node-1" {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestMatchesSeverity(t *testing.T) {
	msg := &AlertMessage{Severity: "critical"}

	if !msg.MatchesSeverity("") {
		t.Fatal("empty filter should match everything")
	}
	if !msg.MatchesSeverity("critical,warning") {
		t.Fatal("listed severity should match")
	}
	if !msg.MatchesSeverity(" Critical , info ") {
		t.Fatal("filter matching should trim spaces and ignore case")
	}
	if msg.MatchesSeverity("info,warning") {
		t.Fatal("unlisted severity should not match")
	}
}

func TestGetDefaultTemplate(t *testing.T) {
	if got := GetDefaultTemplate("grafana"); got != DefaultGrafanaTemplate {
		t.Fatal("grafana source should use grafana template")
	}
	if got := GetDefaultTemplate("prometheus"); got != DefaultPrometheusTemplate {
		t.Fatal("prometheus source should use prometheus template")
	}
	if got := GetDefaultTemplate("unknown"); got != DefaultPrometheusTemplate {
		t.Fatal("unknown source should fall back to prometheus template")
	}
}

func TestRenderTemplate_WithAlertVariables(t *testing.T) {
	var p WebhookPayload
	if err := json.Unmarshal([]byte(alertmanagerPayload), &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	msg := ParseWebhookPayload(&p)

	out, err := engine.NewTemplateRenderer().Render(GetDefaultTemplate(msg.Source), msg.ToVariables())
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if !strings.Contains(out, "HighCPU") || !strings.Contains(out, "critical") {
		t.Fatalf("rendered content missing key fields:\n%s", out)
	}
}
