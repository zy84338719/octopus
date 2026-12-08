package models

import "gorm.io/gorm"

type BotType struct {
	gorm.Model
	Name             string `json:"name" gorm:"column:name"`
	Type             uint   `json:"type" gorm:"column:type;uniqueIndex"`
	Desc             string `json:"desc" gorm:"column:desc"`
	DemoInfo         string `json:"demo_info" gorm:"column:demo_info"`
	Icon             string `json:"icon" gorm:"column:icon"`
	ConfigSchema     string `json:"config_schema" gorm:"column:config_schema;type:text"`
	PayloadTemplates string `json:"payload_templates" gorm:"column:payload_templates;type:text"`
	DefaultHeaders   string `json:"default_headers" gorm:"column:default_headers;type:text"`
	HttpMethod       string `json:"http_method" gorm:"column:http_method;size:16;default:'POST'"`
	SignatureMethod  string `json:"signature_method" gorm:"column:signature_method;size:32"`
	IsSystem         bool   `json:"is_system" gorm:"column:is_system;default:false"`
	Uid              string `json:"uid" gorm:"column:uid;size:64;index"`
	TeamId           string `json:"team_id" gorm:"column:team_id;size:64;index"`
}

func (BotType) TableName() string {
	return "bot_type"
}

// getter 方法满足 adapter.BotTypeView（库化边界：适配器只依赖视图接口，
// 不直接依赖本 GORM 模型；字段与同名前缀 getter 并存无冲突）。

func (b *BotType) GetName() string             { return b.Name }
func (b *BotType) GetType() uint               { return b.Type }
func (b *BotType) GetPayloadTemplates() string { return b.PayloadTemplates }
func (b *BotType) GetDefaultHeaders() string   { return b.DefaultHeaders }
func (b *BotType) GetHttpMethod() string       { return b.HttpMethod }
func (b *BotType) GetSignatureMethod() string  { return b.SignatureMethod }
