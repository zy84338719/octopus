package mysql

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type SendLogRepo struct {
	db *gorm.DB
}

func NewSendLogRepo(db ...*gorm.DB) *SendLogRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &SendLogRepo{db: d}
}

func (r *SendLogRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *SendLogRepo) Create(ctx context.Context, log *models.SendLog) error {
	return r.conn().WithContext(ctx).Create(log).Error
}

func (r *SendLogRepo) FindById(ctx context.Context, id uint) (*models.SendLog, error) {
	var log models.SendLog
	if err := r.conn().WithContext(ctx).First(&log, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

func (r *SendLogRepo) ListByScope(ctx context.Context, uid, role string, taskId uint, status string, platformType uint, startTime, endTime time.Time, page, pageSize int) ([]*models.SendLog, int64, error) {
	var items []*models.SendLog
	db := r.conn().WithContext(ctx).Model(&models.SendLog{})
	if taskId != 0 {
		db = db.Where("task_id = ?", taskId)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if platformType != 0 {
		db = db.Where("platform_type = ?", platformType)
	}
	if !startTime.IsZero() && !endTime.IsZero() {
		db = db.Where("created_at >= ? AND created_at <= ?", startTime, endTime)
	}
	db = ApplyScope(db, uid, role)
	total, q := Paginate(db, page, pageSize)
	if err := q.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *SendLogRepo) StatsByScope(ctx context.Context, uid, role string, startTime, endTime time.Time) ([]models.StatusStats, error) {
	var stats []models.StatusStats

	db := r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Select("status, count(*) as count")

	db = ApplyScope(db, uid, role)
	if !startTime.IsZero() && !endTime.IsZero() {
		db = db.Where("created_at >= ? AND created_at <= ?", startTime, endTime)
	}

	err := db.Group("status").Find(&stats).Error
	return stats, err
}

// FindByIdempotencyKey 幂等预检：按幂等键取全部发送记录
func (r *SendLogRepo) FindByIdempotencyKey(ctx context.Context, key string) ([]*models.SendLog, error) {
	if key == "" {
		return nil, nil
	}
	var items []*models.SendLog
	if err := r.conn().WithContext(ctx).
		Where("idempotency_key = ?", key).
		Order("created_at ASC").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// FindPendingIds 取到期可执行的 pending 行 id（FIFO）
func (r *SendLogRepo) FindPendingIds(ctx context.Context, limit int, now time.Time) ([]uint, error) {
	var ids []uint
	if err := r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Where("status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)", models.SendStatusPending, now).
		Order("created_at ASC").
		Limit(limit).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// ClaimPending CAS 认领：pending → sending，仅 status 仍为 pending 的行会成功（多节点互斥）
func (r *SendLogRepo) ClaimPending(ctx context.Context, ids []uint, node string) ([]uint, error) {
	claimed := make([]uint, 0, len(ids))
	for _, id := range ids {
		res := r.conn().WithContext(ctx).Model(&models.SendLog{}).
			Where("id = ? AND status = ?", id, models.SendStatusPending).
			Updates(map[string]interface{}{
				"status":  models.SendStatusSending,
				"node_id": node,
			})
		if res.Error != nil {
			return claimed, res.Error
		}
		if res.RowsAffected == 1 {
			claimed = append(claimed, id)
		}
	}
	return claimed, nil
}

// RequeueStaleSending 把卡死在 sending 的陈旧行放回 pending（节点崩溃残留）
func (r *SendLogRepo) RequeueStaleSending(ctx context.Context, olderThan time.Time) (int64, error) {
	res := r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Where("status = ? AND updated_at < ?", models.SendStatusSending, olderThan).
		Updates(map[string]interface{}{"status": models.SendStatusPending})
	return res.RowsAffected, res.Error
}

// UpdateSendResult 回写一次投递尝试的结果
func (r *SendLogRepo) UpdateSendResult(ctx context.Context, id uint, status string, errMsg string, statusCode int, duration int64, retryCount int, nextRetryAt *time.Time) error {
	return r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":        status,
			"error_msg":     errMsg,
			"status_code":   statusCode,
			"duration":      duration,
			"retry_count":   retryCount,
			"next_retry_at": nextRetryAt,
		}).Error
}

// CountByStatus 按状态计数
func (r *SendLogRepo) CountByStatus(ctx context.Context, statuses []string) (map[string]int64, error) {
	var rows []models.StatusStats
	db := r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Select("status, count(*) as count")
	if len(statuses) > 0 {
		db = db.Where("status IN ?", statuses)
	}
	if err := db.Group("status").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.Status] = row.Count
	}
	return out, nil
}

// DeleteFinishedBefore 批量删除 before 之前的终态行（保留期清理）。
// 保留期清扫走硬删（deleteHardBySubquery，绕开软删）；1093 派生表包装仍由 gormx.SubqueryIn 承担；pending/sending 行永不清理。
func (r *SendLogRepo) DeleteFinishedBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	sub := r.conn().WithContext(ctx).Model(&models.SendLog{}).
		Select("id").
		Where("status IN ? AND created_at < ?", []string{models.SendStatusSuccess, models.SendStatusFailed}, before).
		Limit(limit)
	res := deleteHardBySubquery(r.conn().WithContext(ctx), &models.SendLog{}, "id", sub)
	return res.RowsAffected, res.Error
}
