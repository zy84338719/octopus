package models

import (
	"time"

	"gorm.io/gorm"
)

// 发送状态机：pending → sending → success/failed（同步发送直接落 success/failed）
const (
	SendStatusPending = "pending"
	SendStatusSending = "sending"
	SendStatusSuccess = "success"
	SendStatusFailed  = "failed"
)

// SendLog 记录每次消息发送的结果日志。
// 异步（outbox）路径下 pending 行即待发送消息载体，由 worker 认领消费；
// IdempotencyKey + ChannelId 组成唯一索引（键为 NULL 时不参与约束），兜底防重复投递。
type SendLog struct {
	gorm.Model
	TaskId uint `json:"task_id" gorm:"column:task_id;index"`
	// BotId 旧 bot 体系残留：从不写入，历史行可能带值。列保留避免迁移，勿在新代码消费。
	BotId        string `json:"bot_id" gorm:"column:bot_id;size:64;index"`
	Status       string `json:"status" gorm:"column:status;size:16;index"` // pending/sending/success/failed
	ErrorMsg     string `json:"error_msg" gorm:"column:error_msg;type:text"`
	Payload      string `json:"payload" gorm:"column:payload;type:text"`
	NodeId       string `json:"node_id" gorm:"column:node_id;size:64"`
	PlatformType uint   `json:"platform_type" gorm:"column:platform_type"`
	MsgType      string `json:"msg_type" gorm:"column:msg_type;size:16"`
	WebhookUrl   string `json:"webhook_url" gorm:"column:webhook_url;size:512"`
	RequestBody  string `json:"request_body" gorm:"column:request_body;type:text"`
	ResponseBody string `json:"response_body" gorm:"column:response_body;type:text"`
	StatusCode   int    `json:"status_code" gorm:"column:status_code"`
	Duration     int64  `json:"duration" gorm:"column:duration"`
	RetryCount   int    `json:"retry_count" gorm:"column:retry_count;default:0"`
	// NextRetryAt 异步重试的下次可执行时间（NULL 表示立即可执行）
	NextRetryAt *time.Time `json:"next_retry_at" gorm:"column:next_retry_at;index"`
	// IdempotencyKey 幂等键（调用方 Idempotency-Key 头），与 ChannelId 联合唯一
	IdempotencyKey *string `json:"idempotency_key" gorm:"column:idempotency_key;size:64;uniqueIndex:idx_sendlog_idem_channel"`
	// FallbackFrom 非零表示本行是降级投递，值为降级来源通道 ID（只降级一层，防循环）
	FallbackFrom uint   `json:"fallback_from" gorm:"column:fallback_from;default:0"`
	ChannelId    uint   `json:"channel_id" gorm:"column:channel_id;index;uniqueIndex:idx_sendlog_idem_channel,priority:2"`
	ChannelName  string `json:"channel_name" gorm:"column:channel_name;size:64"`
	TemplateId   uint   `json:"template_id" gorm:"column:template_id;index"`
	Uid          string `json:"uid" gorm:"column:uid;size:64;index"`
	TeamId       string `json:"team_id" gorm:"column:team_id;size:64;index"`
}

func (SendLog) TableName() string { return "send_log" }

// StatusStats 发送状态统计
type StatusStats struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}
