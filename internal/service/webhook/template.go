package webhook

// DefaultPrometheusTemplate Prometheus 告警默认消息模板
const DefaultPrometheusTemplate = `{{if eq .status "firing"}}🔴 告警触发{{else}}✅ 告警恢复{{end}} {{.title}}

状态: {{.status}}
告警数: {{.alertCount}} (触发: {{.firingCount}}, 恢复: {{.resolvedCount}})
{{- if .severity}}
级别: {{.severity}}
{{- end}}
{{- if .summary}}
摘要: {{.summary}}
{{- end}}
{{- if .description}}
描述: {{.description}}
{{- end}}

{{.alertDetails}}
{{- if .generatorURL}}
源: {{.generatorURL}}
{{- end}}
{{- if .externalURL}}
管理: {{.externalURL}}
{{- end}}`

// DefaultGrafanaTemplate Grafana 告警默认消息模板
const DefaultGrafanaTemplate = `{{if eq .status "firing"}}🔴{{else}}✅{{end}} {{.title}}

状态: {{.status}} {{- if .state}} ({{.state}}){{end}}
告警数: {{.alertCount}} (触发: {{.firingCount}}, 恢复: {{.resolvedCount}})
{{- if .severity}}
级别: {{.severity}}
{{- end}}
{{- if .summary}}
摘要: {{.summary}}
{{- end}}
{{- if .description}}
描述: {{.description}}
{{- end}}
{{- if .message}}
消息: {{.message}}
{{- end}}

{{.alertDetails}}
{{- if .externalURL}}
管理: {{.externalURL}}
{{- end}}`

// DefaultZeusTemplate zeus 定时任务告警默认消息模板
const DefaultZeusTemplate = `{{if eq .event "task_trigger_failed"}}⚠️ {{.title}}{{else}}🔴 {{.title}}{{end}}
{{- if .error}}

错误: {{.error}}
{{- end}}
{{- if .taskCron}}
调度: {{.taskCron}}
{{- end}}
{{- if .httpStatus}}
HTTP 状态: {{.httpStatus}}
{{- end}}
{{- if .durationMs}}
耗时: {{.durationMs}}ms
{{- end}}
{{- if .consecutiveFailures}}
连续失败: {{.consecutiveFailures}} 次
{{- end}}
{{- if .taskUrl}}
任务地址: {{.taskUrl}}
{{- end}}`

// GetDefaultTemplate 根据来源返回默认模板
func GetDefaultTemplate(source string) string {
	switch source {
	case "grafana":
		return DefaultGrafanaTemplate
	case "zeus-task":
		return DefaultZeusTemplate
	case "agent":
		return DefaultAgentTemplate
	default:
		return DefaultPrometheusTemplate
	}
}
