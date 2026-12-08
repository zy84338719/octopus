package mysql

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type AuditLogRepo struct {
	db *gorm.DB
}

func NewAuditLogRepo(db ...*gorm.DB) *AuditLogRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &AuditLogRepo{db: d}
}

func (r *AuditLogRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *AuditLogRepo) Create(ctx context.Context, log *models.AuditLog) error {
	return r.conn().WithContext(ctx).Create(log).Error
}

func (r *AuditLogRepo) List(ctx context.Context, uid, resource string, limit, offset int) ([]*models.AuditLog, int64, error) {
	db := r.conn().WithContext(ctx).Model(&models.AuditLog{})
	if uid != "" {
		db = db.Where("uid = ?", uid)
	}
	if resource != "" {
		db = db.Where("resource = ?", resource)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []*models.AuditLog
	if err := db.Order("id DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}
