package mysql

import (
	"context"
	"time"

	"github.com/oekit/gormx"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type TaskTimerRepo struct {
	db *gorm.DB
}

func NewTaskTimerRepo(db ...*gorm.DB) *TaskTimerRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &TaskTimerRepo{db: d}
}

func (r *TaskTimerRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *TaskTimerRepo) GetByStatus(ctx context.Context, status string) ([]*models.TaskTimer, error) {
	db := r.conn().WithContext(ctx).Model(&models.TaskTimer{}).Where("status = ?", status)
	var timerTasks []*models.TaskTimer
	if err := db.Find(&timerTasks).Error; err != nil {
		return nil, err
	}
	if len(timerTasks) == 0 {
		return nil, nil
	}
	return timerTasks, nil
}

func (r *TaskTimerRepo) Create(ctx context.Context, task *models.TaskTimer) error {
	return r.conn().WithContext(ctx).Create(&task).Error
}

func (r *TaskTimerRepo) Delete(ctx context.Context, task *models.TaskTimer) error {
	return r.conn().WithContext(ctx).Delete(&task).Error
}

func (r *TaskTimerRepo) FindById(ctx context.Context, id uint) (*models.TaskTimer, error) {
	var m models.TaskTimer
	tx := r.conn().WithContext(ctx).First(&m, id)
	if tx.Error != nil {
		if tx.Error == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, tx.Error
	}
	return &m, nil
}

// UpdateFields 按显式字段集合更新：map 保留零值（结构体 Updates 会跳过零值，
// 导致 digest_window_hours 无法关回 0、variables/special_data 无法清空）。
func (r *TaskTimerRepo) UpdateFields(ctx context.Context, id uint, fields map[string]interface{}) error {
	if len(fields) == 0 {
		return nil
	}
	return r.conn().WithContext(ctx).Model(&models.TaskTimer{}).Where("id = ?", id).Updates(fields).Error
}

func (r *TaskTimerRepo) ListByScope(ctx context.Context, uid, role string, startCreatedAt, endCreatedAt int64, page, pageSize int, name, status string) ([]*models.TaskTimer, int64, error) {
	var items []*models.TaskTimer
	db := r.conn().WithContext(ctx).Model(&models.TaskTimer{})
	if startCreatedAt != 0 && endCreatedAt != 0 {
		db = db.Where("created_at BETWEEN ? AND ?", time.UnixMicro(startCreatedAt), time.UnixMicro(endCreatedAt))
	}
	if name != "" {
		// LIKE 通配符转义（gormx#114）：用户输入的 %/_/\ 会改变匹配语义
		//（% 变全匹配），参数化 SQL 只防注入不防通配符注入
		db = db.Where("name LIKE ?", gormx.LikeContains(name))
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	db = ApplyScope(db, uid, role)
	total, q := Paginate(db, page, pageSize)
	if err := q.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *TaskTimerRepo) FindByIdsAndScope(ctx context.Context, ids []uint, uid, role string) ([]models.TaskTimer, error) {
	var tasks []models.TaskTimer
	db := ApplyScope(r.conn().WithContext(ctx).Where("id in ?", ids), uid, role)
	if err := db.Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

func (r *TaskTimerRepo) DeleteByIds(ctx context.Context, ids []uint) error {
	return r.conn().WithContext(ctx).Delete(&[]models.TaskTimer{}, "id in ?", ids).Error
}

func (r *TaskTimerRepo) CountByTemplateId(ctx context.Context, templateId uint) (int64, error) {
	var count int64
	err := r.conn().WithContext(ctx).Model(&models.TaskTimer{}).Where("template_id = ?", templateId).Count(&count).Error
	return count, err
}

func (r *TaskTimerRepo) CountByChannelId(ctx context.Context, channelId uint) (int64, error) {
	var count int64
	err := r.conn().WithContext(ctx).Model(&models.TaskTimer{}).Where("channel_id = ?", channelId).Count(&count).Error
	return count, err
}
