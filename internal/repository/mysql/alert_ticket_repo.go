package mysql

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

type AlertTicketRepo struct {
	db *gorm.DB
}

func NewAlertTicketRepo(db ...*gorm.DB) *AlertTicketRepo {
	var d *gorm.DB
	if len(db) > 0 {
		d = db[0]
	}
	return &AlertTicketRepo{db: d}
}

func (r *AlertTicketRepo) conn() *gorm.DB {
	if r.db != nil {
		return r.db
	}
	return DB
}

func (r *AlertTicketRepo) Create(ctx context.Context, t *models.AlertTicket) error {
	return r.conn().WithContext(ctx).Create(t).Error
}

func (r *AlertTicketRepo) Update(ctx context.Context, t *models.AlertTicket) error {
	return r.conn().WithContext(ctx).Save(t).Error
}

func (r *AlertTicketRepo) FindById(ctx context.Context, id uint) (*models.AlertTicket, error) {
	var t models.AlertTicket
	if err := r.conn().WithContext(ctx).First(&t, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *AlertTicketRepo) FindByFingerprint(ctx context.Context, ingestChannelId uint, fingerprint string) (*models.AlertTicket, error) {
	var t models.AlertTicket
	err := r.conn().WithContext(ctx).
		Where("ingest_channel_id = ? AND fingerprint = ?", ingestChannelId, fingerprint).
		First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

// IncrementSuppressed 原子累加抑制计数：UPDATE ... SET suppressed_count = suppressed_count + 1。
// 多节点并发 ingest 同指纹告警时，读-改-写会造成增量互覆盖，SQL 表达式自增是单语句原子语义。
func (r *AlertTicketRepo) IncrementSuppressed(ctx context.Context, id uint) error {
	return r.conn().WithContext(ctx).Model(&models.AlertTicket{}).
		Where("id = ?", id).
		Update("suppressed_count", gorm.Expr("suppressed_count + 1")).Error
}

func (r *AlertTicketRepo) ResolveByFingerprints(ctx context.Context, ingestChannelId uint, fingerprints []string, at time.Time) (int64, error) {
	if len(fingerprints) == 0 {
		return 0, nil
	}
	res := r.conn().WithContext(ctx).Model(&models.AlertTicket{}).
		Where("ingest_channel_id = ? AND status = ? AND fingerprint IN ?",
			ingestChannelId, models.AlertTicketStatusFiring, fingerprints).
		Updates(map[string]interface{}{
			"status":      models.AlertTicketStatusResolved,
			"resolved_at": at,
		})
	return res.RowsAffected, res.Error
}

func (r *AlertTicketRepo) FindFiringWithEscalation(ctx context.Context) ([]*models.AlertTicket, error) {
	var items []*models.AlertTicket
	// escalate_channel_ids 是 JSON/JSONB 列（MySQL/PG 原生类型）：与字符串 '' 比较
	// 在两种方言都会失败（Invalid JSON text / invalid input syntax for type json）。
	// 用 IS NOT NULL 取候选，空数组由调用方 len(channels)==0 跳过。
	if err := r.conn().WithContext(ctx).
		Where("status = ? AND escalate_channel_ids IS NOT NULL", models.AlertTicketStatusFiring).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ListByFilter 运维面查询（status/source 过滤 + 分页，按 created_at 倒序；非 admin 仅本人）
func (r *AlertTicketRepo) ListByFilter(ctx context.Context, status, source string, page, pageSize int, uid, role string) ([]*models.AlertTicket, int64, error) {
	var items []*models.AlertTicket
	db := ApplyScope(r.conn().WithContext(ctx).Model(&models.AlertTicket{}), uid, role)
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if source != "" {
		db = db.Where("source = ?", source)
	}
	total, q := Paginate(db, page, pageSize)
	if err := q.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// DeleteResolvedBefore 批量删除 before 之前的 resolved 工单（保留期清理）。
// 保留期清扫走硬删（deleteHardBySubquery，绕开软删）；1093 派生表包装仍由 gormx.SubqueryIn 承担；firing 工单永不清理。
func (r *AlertTicketRepo) DeleteResolvedBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	sub := r.conn().WithContext(ctx).Model(&models.AlertTicket{}).
		Select("id").
		Where("status = ? AND created_at < ?", models.AlertTicketStatusResolved, before).
		Limit(limit)
	res := deleteHardBySubquery(r.conn().WithContext(ctx), &models.AlertTicket{}, "id", sub)
	return res.RowsAffected, res.Error
}
