package models

import (
	"time"

	"github.com/oekit/gormx/datatypes"

	"gorm.io/gorm"
)

// 告警工单状态
const (
	AlertTicketStatusFiring   = "firing"
	AlertTicketStatusResolved = "resolved"
)

// AlertTicket 告警工单：入向告警按指纹（fingerprint）建单，支撑 P1 的去重窗口、恢复检测与升级链。
// 指纹在接入通道内唯一；规则未配置 dedup 时用默认指纹（首条告警的 fingerprint 或 alertname|instance 哈希）。
type AlertTicket struct {
	gorm.Model
	IngestChannelId uint   `gorm:"column:ingest_channel_id;index;uniqueIndex:idx_alertticket_fp,priority:1"`
	Fingerprint     string `gorm:"column:fingerprint;size:64;uniqueIndex:idx_alertticket_fp,priority:2"`
	Source          string `gorm:"column:source;size:32"` // prometheus / grafana / zeus
	Status          string `gorm:"column:status;size:16;index"`
	Severity        string `gorm:"column:severity;size:32"`
	Title           string `gorm:"column:title;size:256"`
	// LastMessage 最近一次实际发出的渲染内容（升级重发直接复用，避免模板再渲染漂移）
	LastMessage string `gorm:"column:last_message;type:text"`

	FirstSeenAt    time.Time  `gorm:"column:first_seen_at"`
	LastNotifiedAt time.Time  `gorm:"column:last_notified_at;index"`
	ResolvedAt     *time.Time `gorm:"column:resolved_at"`

	// 去重：窗口内被抑制的通知数（下次放行时以 suppressedCount 模板变量透出）
	SuppressedCount int `gorm:"column:suppressed_count;default:0"`

	// 升级链配置（来自命中规则的 escalate 节，快照到工单）
	EscalateChannelIds datatypes.JSONSlice[uint] `gorm:"column:escalate_channel_ids;size:256"`
	EscalateAfterMin   int                       `gorm:"column:escalate_after_min"`
	EscalateMax        int                       `gorm:"column:escalate_max"`
	EscalatedCount     int                       `gorm:"column:escalated_count;default:0"`
	LastEscalatedAt    *time.Time                `gorm:"column:last_escalated_at"`

	Uid    string `gorm:"column:uid;size:64;index"`
	TeamId string `gorm:"column:team_id;size:64;index"`
}

func (AlertTicket) TableName() string { return "alert_ticket" }

// NextEscalateAt 下次升级到期时间（最近一次通知/升级之后加 after 分钟）
func (t *AlertTicket) NextEscalateAt() time.Time {
	base := t.LastNotifiedAt
	if t.LastEscalatedAt != nil && t.LastEscalatedAt.After(base) {
		base = *t.LastEscalatedAt
	}
	return base.Add(time.Duration(t.EscalateAfterMin) * time.Minute)
}
