package mysql

import (
	"context"
	"errors"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type BotTypeRepo struct {
	db *gorm.DB
}

func NewBotTypeRepo(db ...*gorm.DB) *BotTypeRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &BotTypeRepo{db: d}
}

func (r *BotTypeRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *BotTypeRepo) Create(ctx context.Context, botType *models.BotType) error {
	return r.conn().WithContext(ctx).Create(botType).Error
}

func (r *BotTypeRepo) FindByType(ctx context.Context, typeId uint) (*models.BotType, error) {
	var bt models.BotType
	tx := r.conn().WithContext(ctx).Where("type = ?", typeId).First(&bt)
	if errors.Is(tx.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if tx.Error != nil {
		return nil, tx.Error
	}
	return &bt, nil
}

func (r *BotTypeRepo) Update(ctx context.Context, botType *models.BotType) error {
	return r.conn().WithContext(ctx).Save(botType).Error
}

func (r *BotTypeRepo) Delete(ctx context.Context, typeId uint) error {
	return r.conn().WithContext(ctx).Where("type = ?", typeId).Delete(&models.BotType{}).Error
}

func (r *BotTypeRepo) ListAll(ctx context.Context) ([]models.BotType, error) {
	var botTypes []models.BotType
	err := r.conn().WithContext(ctx).Order("is_system DESC, id ASC").Find(&botTypes).Error
	return botTypes, err
}

func (r *BotTypeRepo) ListBySystemOnly(ctx context.Context) ([]models.BotType, error) {
	var botTypes []models.BotType
	err := r.conn().WithContext(ctx).Where("is_system = ?", true).Order("id ASC").Find(&botTypes).Error
	return botTypes, err
}

func (r *BotTypeRepo) ListByScope(ctx context.Context, uid, role string) ([]models.BotType, error) {
	db := ApplyScopeWithSystem(r.conn().WithContext(ctx).Model(&models.BotType{}), uid, role)

	var botTypes []models.BotType
	err := db.Order("is_system DESC, id ASC").Find(&botTypes).Error
	return botTypes, err
}

// MaxType 取已分配的最大 type 值（**含软删除行**）。
//
// type 的唯一索引不区分软删：只用默认 scope（deleted_at IS NULL）统计，会在
// 「删掉最大 type 后新建」时复用仍被软删行占用的值 → 唯一索引冲突。分配空间
// 必须覆盖历史行，故用 Unscoped。
func (r *BotTypeRepo) MaxType(ctx context.Context) (uint, error) {
	var maxType uint
	err := r.conn().WithContext(ctx).Unscoped().Model(&models.BotType{}).
		Select("COALESCE(MAX(type), 0)").Scan(&maxType).Error
	return maxType, err
}
