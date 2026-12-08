package models

import (
	"gorm.io/gorm"
)

type TaskTimer struct {
	gorm.Model
	Name   string `json:"name,optional" form:"name,optional" gorm:"column:name;size:64;" binding:"required"`
	JobKey string `json:"jobKey,optional" form:"jobKey,optional" gorm:"column:job_key;size:64;"`

	SpecialData string `json:"specialData,optional" form:"specialData,optional" gorm:"column:special_data;size:2048;type:text;"`
	Status      string `json:"status,optional" form:"status,optional" gorm:"column:status;size:32;default:'停用';" binding:"required"`
	// TriggerToken 触发凭证：调度已委托 zeus task，其 HTTP 执行器到点回调
	// POST /api/v2/task/trigger/{token}，token 即本任务的身份凭证（明文存储，同告警接入通道）
	TriggerToken   string `json:"triggerToken,optional" form:"triggerToken,optional" gorm:"column:trigger_token;size:64;index"`
	HolidayTactics string `json:"holidayTactics,optional" form:"holidayTactics,optional" gorm:"column:holiday_tactics;size:32;default:'不操作';" binding:"required"`
	TemplateId     uint   `json:"templateId,optional" gorm:"column:template_id;index"`
	ChannelId      uint   `json:"channelId,optional" gorm:"column:channel_id;index"`
	Variables      string `json:"variables,optional" gorm:"column:variables;type:text"`
	// DigestWindowHours > 0 时本任务为 digest 模式（P3.2）：触发时把该窗口以来未消化的
	// 站内通知（inbox_item，按任务归属人）聚合成一条摘要，用绑定模板渲染后发到绑定通道。
	// 调度仍由 zeus task 托管（cron 到点回调 trigger 端点），octopus 不自建调度。
	DigestWindowHours int    `json:"digestWindowHours,optional" gorm:"column:digest_window_hours;default:0"`
	Uid               string `json:"uid" gorm:"column:uid;size:64;index"`
	TeamId            string `json:"team_id" gorm:"column:team_id;size:64;index"`
}

func (t TaskTimer) TableName() string {
	return "task_timer"
}
