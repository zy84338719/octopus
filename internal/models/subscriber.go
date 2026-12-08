package models

import (
	"fmt"
	"time"

	"github.com/oekit/gormx/datatypes"

	"gorm.io/gorm"
)

// Subscriber 订阅偏好（P3①）：把"通知发给某人"从硬编码通道升级为按人解析。
// Uid 即 zeus iam 的 userId（X-Auth-User-ID），不重建账号体系。
// 路由规则 actions 可配 subscribers: ["<uid>"]，投递时按本偏好解析为该人选择的通道集合。
type Subscriber struct {
	gorm.Model
	Uid    string `gorm:"column:uid;size:64;uniqueIndex"`
	TeamId string `gorm:"column:team_id;size:64;index"`

	DisplayName string `gorm:"column:display_name;size:64"`

	// Channels 偏好接收通道（gormx#80 JSONSlice：nil⇄NULL、[]⇄"[]"，免 Get/Set 五件套）
	Channels datatypes.JSONSlice[uint] `gorm:"column:channels;size:512"`
	// Sources 订阅的来源类型（JSON 字符串数组：agent/prometheus/grafana/zeus）；空 = 订阅全部
	Sources datatypes.JSONSlice[string] `gorm:"column:sources;size:256"`

	// 免打扰窗口（一天内分钟偏移 0-1439；两者相等或为空 = 不启用）。
	// 窗口内非 urgent 通知跳过该订阅人；urgent 始终触达。
	QuietStartMin *int `gorm:"column:quiet_start_min"`
	QuietEndMin   *int `gorm:"column:quiet_end_min"`

	// Enabled 注意不可加 gorm default 标签：否则 Create 时 false（零值）被省略、
	// 落库成 DB 默认 true——"创建即停用"会静默失效。
	Enabled bool `gorm:"column:enabled;not null"`
}

func (Subscriber) TableName() string { return "subscriber" }

// InQuietWindow 判断给定时刻是否落在免打扰窗口内（支持跨午夜，如 22:00→07:00）。
// 未配置窗口（任一为空或相等）返回 false。
func (s *Subscriber) InQuietWindow(now time.Time) bool {
	if s.QuietStartMin == nil || s.QuietEndMin == nil {
		return false
	}
	start, end := *s.QuietStartMin, *s.QuietEndMin
	if start < 0 || start > 1439 || end < 0 || end > 1439 || start == end {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	// 跨午夜：[start, 1440) ∪ [0, end)
	return cur >= start || cur < end
}

// FormatQuiet 管理界面展示用："22:00-07:00"；未配置返回空
func (s *Subscriber) FormatQuiet() string {
	if s.QuietStartMin == nil || s.QuietEndMin == nil {
		return ""
	}
	return fmt.Sprintf("%02d:%02d-%02d:%02d",
		*s.QuietStartMin/60, *s.QuietStartMin%60,
		*s.QuietEndMin/60, *s.QuietEndMin%60)
}
