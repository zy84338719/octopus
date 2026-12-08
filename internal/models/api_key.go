package models

import (
	"time"

	"gorm.io/gorm"
)

// ApiKey 集成方 API Key（P3⑥ octopus 侧先行）：给外部系统发独立凭证（区别于 zeus 网关身份），
// 按 key 限流/审计，多团队共用平台的门槛。激活前提是 zeus 网关为 /api/v2/ext/ 前缀配
// skip_auth（跨仓库协同）；未激活前集成方继续走 zeus JWT。
// 安全形态：库内只存 sha256(key)，明文仅创建响应返回一次；列表/查询按 key_prefix 定位。
type ApiKey struct {
	gorm.Model
	Name      string `gorm:"column:name;size:64"`
	KeyHash   string `gorm:"column:key_hash;size:64;uniqueIndex"`
	KeyPrefix string `gorm:"column:key_prefix;size:16;index"`
	Uid       string `gorm:"column:uid;size:64;index"`
	TeamId    string `gorm:"column:team_id;size:64;index"`

	// RateLimitPerMin 该 key 的调用配额（次/分钟）；0 = 默认 60
	RateLimitPerMin int `gorm:"column:rate_limit_per_min"`

	// Enabled 不可加 gorm default 标签（false 零值会被省略、落库成 true）
	Enabled bool `gorm:"column:enabled;not null"`

	LastUsedAt *time.Time `gorm:"column:last_used_at"`
}

func (ApiKey) TableName() string { return "api_key" }
