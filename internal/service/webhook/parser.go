package webhook

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/oekit/pkg/timex"
)

// ParsedAlert 解析后的告警结构
type ParsedAlert struct {
	Status       string            `json:"status"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     string            `json:"startsAt"`
	EndsAt       string            `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Fingerprint  string            `json:"fingerprint"`
}

// AlertMessage 解析后的告警消息变量
type AlertMessage struct {
	// 通用字段
	Title             string `json:"title"`
	Status            string `json:"status"`
	AlertCount        int    `json:"alertCount"`
	FiringCount       int    `json:"firingCount"`
	ResolvedCount     int    `json:"resolvedCount"`
	Severity          string `json:"severity"`
	Summary           string `json:"summary"`
	Description       string `json:"description"`
	GeneratorURL      string `json:"generatorURL"`
	ExternalURL       string `json:"externalURL"`
	AlertDetails      string `json:"alertDetails"`
	AlertName         string `json:"alertName"`
	Receiver          string `json:"receiver"`
	GroupKey          string `json:"groupKey"`
	CommonLabels      string `json:"commonLabels"`
	CommonAnnotations string `json:"commonAnnotations"`

	// Grafana 专属
	Message string `json:"message"`
	State   string `json:"state"`

	// 来源标识
	Source string `json:"source"` // "prometheus" or "grafana"

	// FirstLabels 首条告警的 labels+annotations 合并，用于模板中直接引用 {{.instance}} 等
	FirstLabels map[string]string `json:"-"`
}

// ParseWebhookPayload 解析 Prometheus/Grafana webhook payload
func ParseWebhookPayload(payload *WebhookPayload) *AlertMessage {
	msg := &AlertMessage{
		Status:            payload.GetStatus(),
		Receiver:          payload.GetReceiver(),
		GroupKey:          payload.GetGroupKey(),
		ExternalURL:       payload.GetExternalURL(),
		CommonLabels:      formatKV(payload.CommonLabels),
		CommonAnnotations: formatKV(payload.CommonAnnotations),
	}

	// 识别来源
	switch payload.GetVersion() {
	case "4":
		msg.Source = "prometheus"
	case "1":
		msg.Source = "grafana"
	default:
		msg.Source = "unknown"
	}

	// Grafana 专属字段
	msg.Title = payload.GetTitle()
	msg.Message = payload.GetMessage()
	msg.State = payload.GetState()

	// 从 commonLabels 提取 severity
	if payload.CommonLabels != nil {
		msg.Severity = payload.CommonLabels["severity"]
	}

	// 从 commonAnnotations 提取 summary/description
	if payload.CommonAnnotations != nil {
		msg.Summary = payload.CommonAnnotations["summary"]
		msg.Description = payload.CommonAnnotations["description"]
	}

	// 解析告警列表
	alerts := payload.GetAlerts()
	msg.AlertCount = len(alerts)

	var details []string
	for i, alert := range alerts {
		status := alert.GetStatus()
		if status == "firing" {
			msg.FiringCount++
		} else if status == "resolved" {
			msg.ResolvedCount++
		}

		// 提取首条告警信息
		if i == 0 {
			msg.GeneratorURL = alert.GetGeneratorURL()
			if alert.Labels != nil {
				msg.AlertName = alert.Labels["alertname"]
				if msg.Severity == "" {
					msg.Severity = alert.Labels["severity"]
				}
			}
			if alert.Annotations != nil {
				if msg.Summary == "" {
					msg.Summary = alert.Annotations["summary"]
				}
				if msg.Description == "" {
					msg.Description = alert.Annotations["description"]
				}
			}
		}

		// 构建告警详情
		details = append(details, formatAlertDetail(i+1, alert))
	}

	// 首条告警的 labels/annotations 提升为顶层模板变量（不覆盖已有 key），
	// 使 {{.instance}}/{{.job}} 等常用标签可直接在模板中引用；
	// commonLabels 也合入（首条告警优先），路由规则条件与模板都能直接引用 env 等公共标签
	if len(alerts) > 0 {
		first := alerts[0]
		msg.FirstLabels = make(map[string]string, len(first.Labels)+len(first.Annotations)+len(payload.CommonLabels))
		for k, v := range payload.CommonLabels {
			msg.FirstLabels[k] = v
		}
		for k, v := range first.Labels {
			msg.FirstLabels[k] = v
		}
		for k, v := range first.Annotations {
			if _, exists := msg.FirstLabels[k]; !exists {
				msg.FirstLabels[k] = v
			}
		}
	}

	msg.AlertDetails = strings.Join(details, "\n")

	// 标题回退
	if msg.Title == "" {
		switch {
		case msg.AlertName != "":
			msg.Title = msg.AlertName
		case msg.Status != "":
			msg.Title = fmt.Sprintf("Alert [%s]", msg.Status)
		default:
			msg.Title = "Alert Notification"
		}
	}

	return msg
}

// MatchesSeverity 判断告警级别是否命中逗号分隔的白名单；白名单为空表示不过滤
func (m *AlertMessage) MatchesSeverity(filter string) bool {
	if filter == "" {
		return true
	}
	sev := strings.ToLower(strings.TrimSpace(m.Severity))
	for _, item := range strings.Split(filter, ",") {
		if strings.ToLower(strings.TrimSpace(item)) == sev {
			return true
		}
	}
	return false
}

// ToVariables 转换为模板变量 map
func (m *AlertMessage) ToVariables() map[string]string {
	vars := map[string]string{
		"title":             m.Title,
		"status":            m.Status,
		"alertCount":        fmt.Sprintf("%d", m.AlertCount),
		"firingCount":       fmt.Sprintf("%d", m.FiringCount),
		"resolvedCount":     fmt.Sprintf("%d", m.ResolvedCount),
		"severity":          m.Severity,
		"summary":           m.Summary,
		"description":       m.Description,
		"generatorURL":      m.GeneratorURL,
		"externalURL":       m.ExternalURL,
		"alertDetails":      m.AlertDetails,
		"alertName":         m.AlertName,
		"receiver":          m.Receiver,
		"groupKey":          m.GroupKey,
		"commonLabels":      m.CommonLabels,
		"commonAnnotations": m.CommonAnnotations,
		"message":           m.Message,
		"state":             m.State,
		"source":            m.Source,
	}
	// 首条告警的标签不覆盖顶层字段（如 alertname/severity 已提升过的除外）
	for k, v := range m.FirstLabels {
		if _, exists := vars[k]; !exists {
			vars[k] = v
		}
	}
	return vars
}

func formatAlertDetail(index int, alert *WebhookAlert) string {
	var parts []string

	status := alert.GetStatus()
	icon := "🔴"
	if status == "resolved" {
		icon = "✅"
	}

	parts = append(parts, fmt.Sprintf("%s #%d [%s]", icon, index, status))

	if alert.Labels != nil {
		// 按 key 排序保证输出稳定
		keys := make([]string, 0, len(alert.Labels))
		for k := range alert.Labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if k == "alertname" {
				continue // 已在标题中显示
			}
			parts = append(parts, fmt.Sprintf("  %s: %s", k, alert.Labels[k]))
		}
	}

	if alert.Annotations != nil {
		if desc, ok := alert.Annotations["description"]; ok && desc != "" {
			parts = append(parts, "  描述: "+desc)
		}
	}

	if alert.GetGeneratorURL() != "" {
		parts = append(parts, "  源: "+alert.GetGeneratorURL())
	}

	// 时间信息（统一以东八区展示）
	startsAt := alert.GetStartsAt()
	if startsAt != "" && startsAt != "0001-01-01T00:00:00Z" {
		if t, ok := timex.ParseFirst(startsAt, time.RFC3339); ok {
			parts = append(parts, "  开始: "+formatAlertTime(t))
		}
	}
	if status == "resolved" && alert.EndsAt != "" && alert.EndsAt != "0001-01-01T00:00:00Z" {
		if t, ok := timex.ParseFirst(alert.EndsAt, time.RFC3339); ok {
			parts = append(parts, "  恢复: "+formatAlertTime(t))
		}
	}

	return strings.Join(parts, "\n")
}

var alertDisplayTZ = time.FixedZone("Asia/Shanghai", 8*3600)

func formatAlertTime(t time.Time) string {
	return t.In(alertDisplayTZ).Format("2006-01-02 15:04:05")
}

func formatKV(kv map[string]string) string {
	if len(kv) == 0 {
		return ""
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+kv[k])
	}
	return strings.Join(parts, ", ")
}
