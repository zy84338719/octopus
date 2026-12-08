package mysql

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type ApiKeyRepo struct {
	db *gorm.DB
}

func NewApiKeyRepo(db ...*gorm.DB) *ApiKeyRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &ApiKeyRepo{db: d}
}

func (r *ApiKeyRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *ApiKeyRepo) Create(ctx context.Context, k *models.ApiKey) error {
	return r.conn().WithContext(ctx).Create(k).Error
}

func (r *ApiKeyRepo) Update(ctx context.Context, k *models.ApiKey) error {
	return r.conn().WithContext(ctx).Save(k).Error
}

func (r *ApiKeyRepo) Delete(ctx context.Context, id uint) error {
	return r.conn().WithContext(ctx).Delete(&models.ApiKey{}, id).Error
}

func (r *ApiKeyRepo) FindById(ctx context.Context, id uint) (*models.ApiKey, error) {
	var k models.ApiKey
	if err := r.conn().WithContext(ctx).First(&k, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &k, nil
}

func (r *ApiKeyRepo) FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.ApiKey, error) {
	var k models.ApiKey
	db := r.conn().WithContext(ctx).Model(&models.ApiKey{})
	db = ApplyScope(db, uid, role)
	if err := db.First(&k, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &k, nil
}

func (r *ApiKeyRepo) ListByScope(ctx context.Context, uid, role string) ([]*models.ApiKey, error) {
	var items []*models.ApiKey
	db := r.conn().WithContext(ctx).Model(&models.ApiKey{})
	db = ApplyScope(db, uid, role)
	if err := db.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// FindByPrefix 认证查找：前缀定位候选行（含停用行——调用方比对哈希后统一按停用拒绝，
// 避免给"key 存在但停用"与"key 不存在"返回可区分的错误语义）
func (r *ApiKeyRepo) FindByPrefix(ctx context.Context, prefix string) ([]*models.ApiKey, error) {
	var items []*models.ApiKey
	if err := r.conn().WithContext(ctx).Where("key_prefix = ?", prefix).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
