package mysql

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type SubscriberRepo struct {
	db *gorm.DB
}

func NewSubscriberRepo(db ...*gorm.DB) *SubscriberRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &SubscriberRepo{db: d}
}

func (r *SubscriberRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *SubscriberRepo) Create(ctx context.Context, s *models.Subscriber) error {
	return r.conn().WithContext(ctx).Create(s).Error
}

func (r *SubscriberRepo) Update(ctx context.Context, s *models.Subscriber) error {
	return r.conn().WithContext(ctx).Save(s).Error
}

func (r *SubscriberRepo) Delete(ctx context.Context, id uint) error {
	// 硬删：uid 有唯一索引，软删行会永久占位，导致"删除后同 uid 重建"撞唯一约束
	// （CountByUid 走默认作用域看不见软删行，dup 校验形同虚设）。偏好行无审计价值。
	return r.conn().WithContext(ctx).Unscoped().Delete(&models.Subscriber{}, id).Error
}

func (r *SubscriberRepo) FindById(ctx context.Context, id uint) (*models.Subscriber, error) {
	var s models.Subscriber
	if err := r.conn().WithContext(ctx).First(&s, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *SubscriberRepo) FindByUid(ctx context.Context, uid string) (*models.Subscriber, error) {
	var s models.Subscriber
	err := r.conn().WithContext(ctx).Where("uid = ?", uid).First(&s).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *SubscriberRepo) ListByScope(ctx context.Context, uid, role string) ([]*models.Subscriber, error) {
	var items []*models.Subscriber
	db := r.conn().WithContext(ctx).Model(&models.Subscriber{})
	db = ApplyScope(db, uid, role)
	if err := db.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// FindByUids 批量取订阅偏好（规则投递解析用，不限 scope——规则作者显式点名）
func (r *SubscriberRepo) FindByUids(ctx context.Context, uids []string) ([]*models.Subscriber, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	var items []*models.Subscriber
	if err := r.conn().WithContext(ctx).Where("uid IN ?", uids).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// CountByUid 重名校验（uid 唯一）
func (r *SubscriberRepo) CountByUid(ctx context.Context, uid string, excludeID uint) (int64, error) {
	var n int64
	db := r.conn().WithContext(ctx).Model(&models.Subscriber{}).Where("uid = ?", uid)
	if excludeID > 0 {
		db = db.Where("id <> ?", excludeID)
	}
	if err := db.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}
