package models

import (
	"encoding/json"

	"github.com/zy84338719/octopus/pkg/channelcfg"
	"github.com/zy84338719/octopus/pkg/crypto"

	"gorm.io/gorm"
)

// ChannelConfig 是 channelcfg.ChannelConfig 的别名（库化边界）：
// 配置契约本体在 pkg/channelcfg（零内部依赖，随适配器抽库），这里保留别名
// 使既有调用点（ParseConfig 返回值、字面量）零改动。
type ChannelConfig = channelcfg.ChannelConfig

// RoutingRule 等路由规则契约同上，本体在 pkg/channelcfg。
type (
	RoutingRule  = channelcfg.RoutingRule
	RuleMatch    = channelcfg.RuleMatch
	RuleAction   = channelcfg.RuleAction
	RuleDedup    = channelcfg.RuleDedup
	RuleSilence  = channelcfg.RuleSilence
	RuleEscalate = channelcfg.RuleEscalate
)

// Channel 通道管理 — 统一的消息发送通道，支持 webhook、email、sms、wechat_mp、wechat_app、dingtalk_work 等类型
type Channel struct {
	gorm.Model
	Name        string `json:"name" gorm:"column:name;size:64;not null"`
	Type        string `json:"type" gorm:"column:type;size:32;not null;index"`
	Description string `json:"description" gorm:"column:description;size:256"`
	Config      string `json:"config" gorm:"column:config;type:text;not null"`
	RefId       *uint  `json:"ref_id" gorm:"column:ref_id;index"` // 关联 BotInfo.ID（仅 webhook 类型）
	Status      uint   `json:"status" gorm:"column:status;default:1"`
	IsDefault   bool   `json:"is_default" gorm:"column:is_default;default:false"`
	Uid         string `json:"uid" gorm:"column:uid;size:64;index"`
	TeamId      string `json:"team_id" gorm:"column:team_id;size:64;index"`
}

func (Channel) TableName() string {
	return "channel"
}

// ParseConfig 解析通道配置 JSON
func (c *Channel) ParseConfig() (*ChannelConfig, error) {
	return channelcfg.Parse(c.Config)
}

// EncryptSensitive 加密敏感字段
func (c *Channel) EncryptSensitive() error {
	cfg, err := c.ParseConfig()
	if err != nil {
		return err
	}
	for _, f := range cfg.GetSensitiveFields(c.Type) {
		if f != nil && *f != "" {
			enc, err := crypto.Encrypt(*f)
			if err != nil {
				return err
			}
			*f = enc
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	c.Config = string(b)
	return nil
}

// DecryptSensitive 解密敏感字段
func (c *Channel) DecryptSensitive() error {
	cfg, err := c.ParseConfig()
	if err != nil {
		return err
	}
	for _, f := range cfg.GetSensitiveFields(c.Type) {
		if f != nil && *f != "" {
			dec, err := crypto.Decrypt(*f)
			if err != nil {
				return err
			}
			*f = dec
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	c.Config = string(b)
	return nil
}

// MaskSensitive 将敏感字段替换为 ****
func (c *Channel) MaskSensitive() error {
	cfg, err := c.ParseConfig()
	if err != nil {
		return err
	}
	for _, f := range cfg.GetSensitiveFields(c.Type) {
		if f != nil && *f != "" {
			*f = crypto.Mask(*f)
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	c.Config = string(b)
	return nil
}
