package webhook

import (
	"path"
	"strings"

	"github.com/zy84338719/octopus/internal/models"
)

// AgentNotifyPayload 智能体平台（zcode / codex / cc 等）的通用通知 payload。
// 智能体在任务完成、请求权限确认等需要人工介入的时机推送此信封，
// 由 octopus 按通道配置的模板渲染后扇出到目标通道。
type AgentNotifyPayload struct {
	Source      string            `json:"source"`     // 固定为 "agent"
	Agent       string            `json:"agent"`      // 平台标识：zcode / codex / cc / ...
	Event       string            `json:"event"`      // task_complete / permission_request / error / ...
	SessionID   string            `json:"session_id"` // 智能体会话 ID（非空时建立会话状态跟踪）
	Priority    string            `json:"priority"`   // info / normal / urgent（缺省按事件默认映射）
	Title       string            `json:"title"`      // 可选，缺省按 event 生成
	Message     string            `json:"message"`    // 补充说明（工具名、原因等）
	Project     string            `json:"project"`    // 工作目录
	ProjectName string            `json:"project_name"`
	Branch      string            `json:"branch"` // git 分支（可选）
	Model       string            `json:"model"`  // 模型标识（可选）
	Extra       map[string]string `json:"extra"`  // 平台特有字段，键名直接透出为模板变量
}

// AgentMessage 解析后的智能体通知消息变量
type AgentMessage struct {
	Source      string            `json:"source"`
	Agent       string            `json:"agent"`
	Event       string            `json:"event"`
	EventText   string            `json:"eventText"`
	Priority    string            `json:"priority"`
	Title       string            `json:"title"`
	Message     string            `json:"message"`
	SessionID   string            `json:"sessionId"`
	Project     string            `json:"project"`
	ProjectName string            `json:"projectName"`
	Branch      string            `json:"branch"`
	Model       string            `json:"model"`
	Extra       map[string]string `json:"extra,omitempty"` // 平台特有变量，键名直接透出
}

// agentEventText 事件 → 中文描述
var agentEventText = map[string]string{
	"task_complete":      "任务完成，等待你的指示",
	"stop":               "回合结束，等待你的指示",
	"permission_request": "请求权限确认",
	"input_required":     "需要你的输入",
	"notification":       "需要你关注",
	"error":              "执行出错",
	"session_start":      "会话开始",
	"session_end":        "会话结束",
}

// IsAgentNotifyPayload 判断 payload 是否为智能体通知信封
func (p *AgentNotifyPayload) IsAgentNotifyPayload() bool {
	return p != nil && p.Source == "agent" && p.Agent != ""
}

// ParseAgentPayload 解析智能体通知 payload 为模板变量结构
func ParseAgentPayload(payload *AgentNotifyPayload) *AgentMessage {
	msg := &AgentMessage{
		Source:      payload.Source,
		Agent:       payload.Agent,
		Event:       payload.Event,
		Priority:    payload.Priority,
		Message:     payload.Message,
		SessionID:   payload.SessionID,
		Project:     payload.Project,
		ProjectName: payload.ProjectName,
		Branch:      payload.Branch,
		Model:       payload.Model,
		Extra:       payload.Extra,
	}
	if msg.Event == "" {
		msg.Event = "task_complete"
	}
	if text, ok := agentEventText[msg.Event]; ok {
		msg.EventText = text
	} else {
		msg.EventText = msg.Event
	}
	if msg.ProjectName == "" && msg.Project != "" {
		msg.ProjectName = strings.TrimSuffix(path.Base(msg.Project), "/")
	}
	// 优先级：显式指定 > 事件默认映射（需人工介入的事件视为 urgent）
	if msg.Priority == "" {
		msg.Priority = DefaultAgentPriority(msg.Event)
	}
	msg.Title = payload.Title
	if msg.Title == "" {
		msg.Title = msg.Agent + " " + msg.EventText
	}
	return msg
}

// DefaultAgentPriority 事件默认优先级映射
func DefaultAgentPriority(event string) string {
	switch event {
	case "permission_request", "input_required":
		return models.PriorityUrgent
	case "error":
		return models.PriorityNormal
	default:
		return models.PriorityInfo
	}
}

// AgentEventState 事件 → 会话状态机迁移（及是否值得人工确认）
func AgentEventState(event string) (state string, reminderWorthy bool) {
	switch event {
	case "permission_request":
		return models.AgentSessionWaitingPermission, true
	case "input_required":
		return models.AgentSessionWaitingInput, true
	case "error":
		return models.AgentSessionError, false
	case "session_end":
		return models.AgentSessionDone, false
	default:
		return models.AgentSessionRunning, false
	}
}

// ToVariables 转换为模板变量 map（Extra 键先合入，重名时以标准变量为准）
func (m *AgentMessage) ToVariables() map[string]string {
	vars := make(map[string]string, len(m.Extra)+13)
	for k, v := range m.Extra {
		vars[k] = v
	}
	vars["source"] = m.Source
	vars["agent"] = m.Agent
	vars["event"] = m.Event
	vars["eventText"] = m.EventText
	vars["priority"] = m.Priority
	vars["title"] = m.Title
	vars["message"] = m.Message
	vars["sessionId"] = m.SessionID
	vars["project"] = m.Project
	vars["projectName"] = m.ProjectName
	vars["branch"] = m.Branch
	vars["model"] = m.Model
	return vars
}

// DefaultAgentTemplate 智能体通知默认消息模板
const DefaultAgentTemplate = `{{if eq .event "error"}}❌ {{else if eq .event "permission_request"}}🔐 {{else if eq .event "input_required"}}⏳ {{else}}🤖 {{end}}{{.title}}
{{- if .message}}

{{.message}}
{{- end}}
{{- if .projectName}}

项目: {{.projectName}}
{{- end}}
{{- if .branch}}

分支: {{.branch}}
{{- end}}`
