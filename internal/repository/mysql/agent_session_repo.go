package mysql

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type AgentSessionRepo struct {
	db *gorm.DB
}

func NewAgentSessionRepo(db ...*gorm.DB) *AgentSessionRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &AgentSessionRepo{db: d}
}

func (r *AgentSessionRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *AgentSessionRepo) Create(ctx context.Context, s *models.AgentSession) error {
	return r.conn().WithContext(ctx).Create(s).Error
}

func (r *AgentSessionRepo) Update(ctx context.Context, s *models.AgentSession) error {
	return r.conn().WithContext(ctx).Save(s).Error
}

func (r *AgentSessionRepo) FindById(ctx context.Context, id uint) (*models.AgentSession, error) {
	var s models.AgentSession
	if err := r.conn().WithContext(ctx).First(&s, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *AgentSessionRepo) FindBySessionId(ctx context.Context, sessionId string) (*models.AgentSession, error) {
	var s models.AgentSession
	err := r.conn().WithContext(ctx).Where("session_id = ?", sessionId).First(&s).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

// FindBySessionIdAndUid 按会话 ID + 归属人查询（agent 侧回传 API 的 scope 隔离）
func (r *AgentSessionRepo) FindBySessionIdAndUid(ctx context.Context, sessionId, uid string) (*models.AgentSession, error) {
	var s models.AgentSession
	err := r.conn().WithContext(ctx).
		Where("session_id = ? AND uid = ?", sessionId, uid).
		First(&s).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *AgentSessionRepo) FindDueForReminder(ctx context.Context) ([]*models.AgentSession, error) {
	var items []*models.AgentSession
	if err := r.conn().WithContext(ctx).
		Where("reminder_worthy = ? AND acked_at IS NULL AND escalated_count < escalate_max", true).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ListByFilter 管理端查询（agent/state/priority 过滤 + 分页；非 admin 仅本人）
func (r *AgentSessionRepo) ListByFilter(ctx context.Context, agent, state, priority string, page, pageSize int, uid, role string) ([]*models.AgentSession, int64, error) {
	var items []*models.AgentSession
	db := ApplyScope(r.conn().WithContext(ctx).Model(&models.AgentSession{}), uid, role)
	if agent != "" {
		db = db.Where("agent = ?", agent)
	}
	if state != "" {
		db = db.Where("state = ?", state)
	}
	if priority != "" {
		db = db.Where("priority = ?", priority)
	}
	total, q := Paginate(db, page, pageSize)
	if err := q.Order("last_event_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// DeleteFinishedBefore 批量删除 before 之前的终态（done/error）会话（保留期清理）。
// 保留期清扫走硬删（deleteHardBySubquery，绕开软删）；1093 派生表包装仍由 gormx.SubqueryIn 承担；running/waiting 态会话永不清理。
func (r *AgentSessionRepo) DeleteFinishedBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	sub := r.conn().WithContext(ctx).Model(&models.AgentSession{}).
		Select("id").
		Where("state IN ? AND last_event_at < ?", []string{models.AgentSessionDone, models.AgentSessionError}, before).
		Limit(limit)
	res := deleteHardBySubquery(r.conn().WithContext(ctx), &models.AgentSession{}, "id", sub)
	return res.RowsAffected, res.Error
}
