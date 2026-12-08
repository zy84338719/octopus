package models

import (
	"time"

	"gorm.io/gorm"
)

// InboxItem 站内收件箱条目（P3.3）：每条入站通知（agent/告警/zeus）在扇出的同时
// 按接入通道归属人落一条 inbox，漏掉的 IM 消息有地方查；也是 digest 聚合的数据源。
// 与 send_log 的关系：send_log 是"每通道一次投递"的日志，inbox 是"每事件一条"的通知流。
type InboxItem struct {
	gorm.Model
	// Uid 复合索引前缀：idx_inbox_uid_read（未读数/未读列表）、idx_inbox_uid_digest（digest 聚合查询）
	Uid    string `gorm:"column:uid;size:64;index;index:idx_inbox_uid_read,priority:1;index:idx_inbox_uid_digest,priority:1"`
	TeamId string `gorm:"column:team_id;size:64;index"`

	// Source 通知来源：agent / prometheus / grafana / zeus
	Source string `gorm:"column:source;size:32;index"`
	// Ref 来源引用：agent 为 session_id，prometheus/zeus 为告警指纹/任务标识（可空）
	Ref string `gorm:"column:ref;size:128;index"`

	Title   string `gorm:"column:title;size:256"`
	Content string `gorm:"column:content;type:text"`
	// Priority info / normal / urgent（agent 事件优先级；告警侧取 severity，缺省 normal）
	Priority string `gorm:"column:priority;size:16;index"`

	IngestChannelId   uint   `gorm:"column:ingest_channel_id;index"`
	IngestChannelName string `gorm:"column:ingest_channel_name;size:64"`

	// ReadAt 站内已读时间（IM 侧确认不改变站内已读状态）
	ReadAt *time.Time `gorm:"column:read_at;index:idx_inbox_uid_read,priority:2"`
	// DigestedAt 已被 digest 任务聚合发送的时间（防重复聚合）
	DigestedAt *time.Time `gorm:"column:digested_at;index;index:idx_inbox_uid_digest,priority:2"`
}

func (InboxItem) TableName() string { return "inbox_item" }
