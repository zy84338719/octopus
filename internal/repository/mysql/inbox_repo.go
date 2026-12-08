package mysql

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"

	"gorm.io/gorm"
)

type InboxRepo struct {
	db *gorm.DB
}

func NewInboxRepo(db ...*gorm.DB) *InboxRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &InboxRepo{db: d}
}

func (r *InboxRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *InboxRepo) Create(ctx context.Context, item *models.InboxItem) error {
	return r.conn().WithContext(ctx).Create(item).Error
}

// InboxFilter 类型别名：接口层类型（repository.InboxFilter），实现签名直接匹配接口
type InboxFilter = repository.InboxFilter

func (r *InboxRepo) List(ctx context.Context, f InboxFilter) ([]*models.InboxItem, int64, error) {
	var items []*models.InboxItem
	db := r.conn().WithContext(ctx).Model(&models.InboxItem{})
	db = ApplyScope(db, f.Uid, f.Role)
	if f.UnreadOnly {
		db = db.Where("read_at IS NULL")
	}
	if f.Source != "" {
		db = db.Where("source = ?", f.Source)
	}
	if f.Priority != "" {
		db = db.Where("priority = ?", f.Priority)
	}
	total, q := Paginate(db, f.Page, f.PageSize)
	if err := q.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *InboxRepo) UnreadCount(ctx context.Context, uid, role string) (int64, error) {
	var n int64
	db := r.conn().WithContext(ctx).Model(&models.InboxItem{}).Where("read_at IS NULL")
	db = ApplyScope(db, uid, role)
	if err := db.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// UnreadCountAll 全用户未读合计（指标暴露用，不加 scope）
func (r *InboxRepo) UnreadCountAll(ctx context.Context) (int64, error) {
	var n int64
	if err := r.conn().WithContext(ctx).Model(&models.InboxItem{}).
		Where("read_at IS NULL").Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// MarkRead 标记已读；allIDs=true 时标记该 scope 全部未读。返回实际标记条数。
func (r *InboxRepo) MarkRead(ctx context.Context, uid, role string, ids []uint, all bool) (int64, error) {
	db := r.conn().WithContext(ctx).Model(&models.InboxItem{}).Where("read_at IS NULL")
	db = ApplyScope(db, uid, role)
	if !all {
		if len(ids) == 0 {
			return 0, nil
		}
		db = db.Where("id IN ?", ids)
	}
	res := db.Updates(map[string]interface{}{"read_at": time.Now()})
	return res.RowsAffected, res.Error
}

// ListDueForDigest 取待消化条目（digest 聚合数据源）：窗口起点以来未消化的行
func (r *InboxRepo) ListDueForDigest(ctx context.Context, uid string, since time.Time, limit int) ([]*models.InboxItem, error) {
	var items []*models.InboxItem
	if err := r.conn().WithContext(ctx).
		Where("uid = ? AND digested_at IS NULL AND created_at >= ?", uid, since).
		Order("created_at ASC").
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// MarkDigested 标记已消化（digest 发送成功后调用，防重复聚合）
func (r *InboxRepo) MarkDigested(ctx context.Context, ids []uint, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return r.conn().WithContext(ctx).Model(&models.InboxItem{}).
		Where("id IN ?", ids).
		Update("digested_at", at).Error
}

// DeleteDigestedReadBefore 批量删除 before 之前已消化且已读的收件箱行（保留期清理）。
// 保留期清扫走硬删（deleteHardBySubquery，绕开软删）；1093 派生表包装仍由 gormx.SubqueryIn 承担；未消化或未读的行永不清理。
func (r *InboxRepo) DeleteDigestedReadBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	sub := r.conn().WithContext(ctx).Model(&models.InboxItem{}).
		Select("id").
		Where("digested_at IS NOT NULL AND read_at IS NOT NULL AND created_at < ?", before).
		Limit(limit)
	res := deleteHardBySubquery(r.conn().WithContext(ctx), &models.InboxItem{}, "id", sub)
	return res.RowsAffected, res.Error
}
