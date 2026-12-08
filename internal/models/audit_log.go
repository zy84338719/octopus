package models

import "gorm.io/gorm"

type AuditLog struct {
	gorm.Model
	Uid        string `json:"uid" gorm:"column:uid;size:64;index"`
	Action     string `json:"action" gorm:"column:action;size:32"`
	Resource   string `json:"resource" gorm:"column:resource;size:32"`
	ResourceId string `json:"resource_id" gorm:"column:resource_id;size:64"`
	Detail     string `json:"detail" gorm:"column:detail;type:text"`
	IP         string `json:"ip" gorm:"column:ip;size:64"`
}

func (AuditLog) TableName() string { return "audit_log" }
