package models

import "gorm.io/gorm"

type MsgTemplate struct {
	gorm.Model
	Name            string `json:"name" gorm:"column:name;size:64;not null"`
	Description     string `json:"description" gorm:"column:description;size:256"`
	TemplateContent string `json:"template_content" gorm:"column:template_content;type:text;not null"`
	Variables       string `json:"variables" gorm:"column:variables;type:text"`                    // JSON: [{name,type,required,default,description}]
	Category        string `json:"category" gorm:"column:category;size:32;index;default:'custom'"` // alert|report|notification|custom
	IsDefault       bool   `json:"is_default" gorm:"column:is_default;default:false"`
	Uid             string `json:"uid" gorm:"column:uid;size:64;index"`
	TeamId          string `json:"team_id" gorm:"column:team_id;size:64;index"`
}

func (MsgTemplate) TableName() string {
	return "msg_template"
}
