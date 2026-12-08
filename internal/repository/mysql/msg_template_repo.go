package mysql

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type MsgTemplateRepo struct {
	db *gorm.DB
}

func NewMsgTemplateRepo(db ...*gorm.DB) *MsgTemplateRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &MsgTemplateRepo{db: d}
}

func (r *MsgTemplateRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *MsgTemplateRepo) Create(ctx context.Context, t *models.MsgTemplate) error {
	return r.conn().WithContext(ctx).Create(t).Error
}

func (r *MsgTemplateRepo) Update(ctx context.Context, t *models.MsgTemplate) error {
	return r.conn().WithContext(ctx).Save(t).Error
}

func (r *MsgTemplateRepo) Delete(ctx context.Context, id uint) error {
	return r.conn().WithContext(ctx).Delete(&models.MsgTemplate{}, id).Error
}

func (r *MsgTemplateRepo) FindById(ctx context.Context, id uint) (*models.MsgTemplate, error) {
	var t models.MsgTemplate
	err := r.conn().WithContext(ctx).First(&t, id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &t, err
}

func (r *MsgTemplateRepo) ListAll(ctx context.Context) ([]*models.MsgTemplate, error) {
	var templates []*models.MsgTemplate
	err := r.conn().WithContext(ctx).Order("category ASC, name ASC").Find(&templates).Error
	return templates, err
}

func (r *MsgTemplateRepo) ListByScope(ctx context.Context, uid, role, category string) ([]*models.MsgTemplate, error) {
	db := r.conn().WithContext(ctx).Model(&models.MsgTemplate{})
	if category != "" {
		db = db.Where("category = ?", category)
	}
	// 内置模板（is_default）对所有用户只读可见
	db = ApplyScopeOrBuiltin(db, uid, role, "is_default")

	var templates []*models.MsgTemplate
	err := db.Order("category ASC, name ASC").Find(&templates).Error
	return templates, err
}

func (r *MsgTemplateRepo) FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.MsgTemplate, error) {
	var t models.MsgTemplate
	db := ApplyScope(r.conn().WithContext(ctx).Where("id = ?", id), uid, role)
	err := db.First(&t).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &t, err
}

// FindByIdAndScopeOrBuiltin 渲染/引用场景：本人模板或内置（is_default）模板可读。
func (r *MsgTemplateRepo) FindByIdAndScopeOrBuiltin(ctx context.Context, id uint, uid, role string) (*models.MsgTemplate, error) {
	var t models.MsgTemplate
	db := ApplyScopeOrBuiltin(r.conn().WithContext(ctx).Where("id = ?", id), uid, role, "is_default")
	err := db.First(&t).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &t, err
}
