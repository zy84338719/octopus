package mysql

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type ChannelRepo struct {
	db *gorm.DB
}

func NewChannelRepo(db ...*gorm.DB) *ChannelRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &ChannelRepo{db: d}
}

func (r *ChannelRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *ChannelRepo) Create(ctx context.Context, ch *models.Channel) error {
	return r.conn().WithContext(ctx).Create(ch).Error
}

func (r *ChannelRepo) Update(ctx context.Context, ch *models.Channel) error {
	return r.conn().WithContext(ctx).Save(ch).Error
}

func (r *ChannelRepo) Delete(ctx context.Context, id uint) error {
	return r.conn().WithContext(ctx).Delete(&models.Channel{}, id).Error
}

func (r *ChannelRepo) FindById(ctx context.Context, id uint) (*models.Channel, error) {
	var ch models.Channel
	err := r.conn().WithContext(ctx).First(&ch, id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &ch, err
}

// FindByIDs 批量按 ID 载入通道（engine Enqueue 批量补通道名用）。
func (r *ChannelRepo) FindByIDs(ctx context.Context, ids []uint) ([]*models.Channel, error) {
	out := make([]*models.Channel, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	err := r.conn().WithContext(ctx).Where("id IN ?", ids).Find(&out).Error
	return out, err
}

func (r *ChannelRepo) FindByRefId(ctx context.Context, refId uint) (*models.Channel, error) {
	var ch models.Channel
	err := r.conn().WithContext(ctx).Where("ref_id = ?", refId).First(&ch).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &ch, err
}

func (r *ChannelRepo) List(ctx context.Context, channelType string, page, pageSize int) ([]*models.Channel, int64, error) {
	var items []*models.Channel
	db := r.conn().WithContext(ctx).Model(&models.Channel{})
	if channelType != "" {
		db = db.Where("type = ?", channelType)
	}
	total, q := Paginate(db, page, pageSize)
	if err := q.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *ChannelRepo) ListByScope(ctx context.Context, uid, role, channelType string) ([]*models.Channel, error) {
	db := r.conn().WithContext(ctx).Model(&models.Channel{})
	if channelType != "" {
		db = db.Where("type = ?", channelType)
	}
	db = ApplyScope(db, uid, role)

	var channels []*models.Channel
	err := db.Order("created_at DESC").Find(&channels).Error
	return channels, err
}

func (r *ChannelRepo) FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.Channel, error) {
	var ch models.Channel
	db := ApplyScope(r.conn().WithContext(ctx).Where("id = ?", id), uid, role)
	err := db.First(&ch).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &ch, err
}

// FindByType 返回指定类型的全部通道（不分页，供接入类通道做 token 匹配等场景）
func (r *ChannelRepo) FindByType(ctx context.Context, channelType string) ([]*models.Channel, error) {
	var channels []*models.Channel
	err := r.conn().WithContext(ctx).
		Where("type = ?", channelType).
		Order("created_at DESC").
		Find(&channels).Error
	return channels, err
}

// CountByName 统计同名通道数量（excludeID > 0 时排除自身），用于重名校验
func (r *ChannelRepo) CountByName(ctx context.Context, name string, excludeID uint) (int64, error) {
	q := r.conn().WithContext(ctx).Model(&models.Channel{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}
