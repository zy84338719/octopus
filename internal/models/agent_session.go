package models

import (
	"time"

	"github.com/oekit/gormx/datatypes"

	"gorm.io/gorm"
)

// agent 会话状态
const (
	AgentSessionRunning           = "running"
	AgentSessionWaitingPermission = "waiting_permission"
	AgentSessionWaitingInput      = "waiting_input"
	AgentSessionDone              = "done"
	AgentSessionError             = "error"
)

// 通知优先级
const (
	PriorityInfo   = "info"
	PriorityNormal = "normal"
	PriorityUrgent = "urgent"
)

// AgentSession 智能体会话：agent 事件按 session_id 聚合为有状态会话（P2），
// 支撑双向确认（IM 指令 ack）与待确认升级提醒。
// session_id 为空的 agent 通知不入会话（保持无状态渲染扇出）。
type AgentSession struct {
	gorm.Model
	SessionId string `gorm:"column:session_id;size:128;uniqueIndex:idx_agentsession_sid"`
	Agent     string `gorm:"column:agent;size:32;index"`

	Project     string `gorm:"column:project;size:256"`
	ProjectName string `gorm:"column:project_name;size:128"`
	Branch      string `gorm:"column:branch;size:128"`
	ModelName   string `gorm:"column:model;size:64"`

	// State 会话状态机：running / waiting_permission / waiting_input / done / error
	State string `gorm:"column:state;size:24;index"`
	// ReminderWorthy 最近事件是否需要人工确认（permission_request / input_required）；
	// 提醒 worker 只对 true 且未 ack 的会话做到期重发
	ReminderWorthy bool `gorm:"column:reminder_worthy;index"`

	// Priority 最近事件的优先级：info / normal / urgent（payload 显式指定或按事件默认映射）
	Priority string `gorm:"column:priority;size:16"`

	LastEvent   string    `gorm:"column:last_event;size:64"`
	LastMessage string    `gorm:"column:last_message;type:text"`
	LastEventAt time.Time `gorm:"column:last_event_at;index"`

	// 会话首次扇出的目标通道（JSON 数组），提醒重发兜底用
	//（gormx#80 JSONSlice：nil⇄NULL、[]⇄"[]"，读写免 Get/Set 五件套）
	TargetChannelIds datatypes.JSONSlice[uint] `gorm:"column:target_channel_ids;size:256"`

	// AckedBy/AckedAt IM 侧指令确认（ok/deny）记录；deny 带 AckReason。
	// LastAckAction 记录最近一次确认动作（approve/deny/done），agent 侧回传
	// （GET /api/v2/ext/agent/ack 轮询）据此把结果写回 agent 终端。
	AckedBy       string     `gorm:"column:acked_by;size:64"`
	AckedAt       *time.Time `gorm:"column:acked_at"`
	AckReason     string     `gorm:"column:ack_reason;size:256"`
	LastAckAction string     `gorm:"column:last_ack_action;size:16"`

	// 升级提醒配置（来自 agent 通道配置快照）
	EscalateChannelIds datatypes.JSONSlice[uint] `gorm:"column:escalate_channel_ids;size:256"`
	EscalateAfterMin   int                       `gorm:"column:escalate_after_min"`
	EscalateMax        int                       `gorm:"column:escalate_max"`
	EscalatedCount     int                       `gorm:"column:escalated_count;default:0"`
	LastEscalatedAt    *time.Time                `gorm:"column:last_escalated_at"`

	Uid    string `gorm:"column:uid;size:64;index"`
	TeamId string `gorm:"column:team_id;size:64;index"`
}

func (AgentSession) TableName() string { return "agent_session" }

// NextReminderAt 下次提醒到期时间
func (s *AgentSession) NextReminderAt() time.Time {
	base := s.LastEventAt
	if s.LastEscalatedAt != nil && s.LastEscalatedAt.After(base) {
		base = *s.LastEscalatedAt
	}
	return base.Add(time.Duration(s.EscalateAfterMin) * time.Minute)
}

// ProjectNameOrAgent 提醒文案里的主体标识：项目名优先，缺省用 agent 平台名
func (s *AgentSession) ProjectNameOrAgent() string {
	if s.ProjectName != "" {
		return s.ProjectName
	}
	return s.Agent
}
