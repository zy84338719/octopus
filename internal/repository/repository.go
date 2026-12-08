package repository

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"
)

// ─── Repository 接口定义 ─────────────────────────────────────────────────────

type ChannelRepository interface {
	Create(ctx context.Context, ch *models.Channel) error
	Update(ctx context.Context, ch *models.Channel) error
	Delete(ctx context.Context, id uint) error
	FindById(ctx context.Context, id uint) (*models.Channel, error)
	// FindByIDs 批量按 ID 载入（Enqueue 批量补通道名的单查询形态；engine 内部可信路径，不做 scope 过滤）
	FindByIDs(ctx context.Context, ids []uint) ([]*models.Channel, error)
	FindByRefId(ctx context.Context, refId uint) (*models.Channel, error)
	FindByType(ctx context.Context, channelType string) ([]*models.Channel, error)
	List(ctx context.Context, channelType string, page, pageSize int) ([]*models.Channel, int64, error)
	ListByScope(ctx context.Context, uid, role, channelType string) ([]*models.Channel, error)
	FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.Channel, error)
	CountByName(ctx context.Context, name string, excludeID uint) (int64, error)
}

type MsgTemplateRepository interface {
	Create(ctx context.Context, t *models.MsgTemplate) error
	Update(ctx context.Context, t *models.MsgTemplate) error
	Delete(ctx context.Context, id uint) error
	FindById(ctx context.Context, id uint) (*models.MsgTemplate, error)
	ListByScope(ctx context.Context, uid, role, category string) ([]*models.MsgTemplate, error)
	FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.MsgTemplate, error)
	// FindByIdAndScopeOrBuiltin 渲染/引用场景：本人模板或内置（is_default）模板可读。
	FindByIdAndScopeOrBuiltin(ctx context.Context, id uint, uid, role string) (*models.MsgTemplate, error)
}

type TaskTimerRepository interface {
	Create(ctx context.Context, task *models.TaskTimer) error
	// UpdateFields 按显式字段集合更新（map 保留零值语义：digest_window_hours=0、
	// variables="" 等清零必须能落库；结构体 Updates 会跳过零值）。
	UpdateFields(ctx context.Context, id uint, fields map[string]interface{}) error
	Delete(ctx context.Context, task *models.TaskTimer) error
	FindById(ctx context.Context, id uint) (*models.TaskTimer, error)
	GetByStatus(ctx context.Context, status string) ([]*models.TaskTimer, error)
	ListByScope(ctx context.Context, uid, role string, startCreatedAt, endCreatedAt int64, page, pageSize int, name, status string) ([]*models.TaskTimer, int64, error)
	FindByIdsAndScope(ctx context.Context, ids []uint, uid, role string) ([]models.TaskTimer, error)
	DeleteByIds(ctx context.Context, ids []uint) error
	CountByChannelId(ctx context.Context, channelId uint) (int64, error)
	CountByTemplateId(ctx context.Context, templateId uint) (int64, error)
}

type SendLogRepository interface {
	Create(ctx context.Context, log *models.SendLog) error
	FindById(ctx context.Context, id uint) (*models.SendLog, error)
	ListByScope(ctx context.Context, uid, role string, taskId uint, status string, platformType uint, startTime, endTime time.Time, page, pageSize int) ([]*models.SendLog, int64, error)
	StatsByScope(ctx context.Context, uid, role string, startTime, endTime time.Time) ([]models.StatusStats, error)
	// 幂等预检：按幂等键取全部发送记录
	FindByIdempotencyKey(ctx context.Context, key string) ([]*models.SendLog, error)
	// outbox：取到期可执行的 pending 行 id（FIFO）
	FindPendingIds(ctx context.Context, limit int, now time.Time) ([]uint, error)
	// outbox：CAS 认领 pending → sending，返回实际认领成功的 id 集合
	ClaimPending(ctx context.Context, ids []uint, node string) ([]uint, error)
	// outbox：把卡死在 sending 的陈旧行（节点崩溃残留）放回 pending
	RequeueStaleSending(ctx context.Context, olderThan time.Time) (int64, error)
	// outbox：回写一次投递尝试的结果
	UpdateSendResult(ctx context.Context, id uint, status string, errMsg string, statusCode int, duration int64, retryCount int, nextRetryAt *time.Time) error
	// outbox：按状态计数（指标暴露用）
	CountByStatus(ctx context.Context, statuses []string) (map[string]int64, error)
	// 保留期清理：批量删除 before 之前的终态行（success/failed），返回删除数；pending/sending 不动
	DeleteFinishedBefore(ctx context.Context, before time.Time, limit int) (int64, error)
}

type BotTypeRepository interface {
	Create(ctx context.Context, botType *models.BotType) error
	Update(ctx context.Context, botType *models.BotType) error
	Delete(ctx context.Context, typeId uint) error
	FindByType(ctx context.Context, typeId uint) (*models.BotType, error)
	ListAll(ctx context.Context) ([]models.BotType, error)
	ListBySystemOnly(ctx context.Context) ([]models.BotType, error)
	ListByScope(ctx context.Context, uid, role string) ([]models.BotType, error)
	MaxType(ctx context.Context) (uint, error)
}

type AuditLogRepository interface {
	Create(ctx context.Context, log *models.AuditLog) error
	List(ctx context.Context, uid, resource string, limit, offset int) ([]*models.AuditLog, int64, error)
}

type AlertTicketRepository interface {
	Create(ctx context.Context, t *models.AlertTicket) error
	Update(ctx context.Context, t *models.AlertTicket) error
	FindById(ctx context.Context, id uint) (*models.AlertTicket, error)
	FindByFingerprint(ctx context.Context, ingestChannelId uint, fingerprint string) (*models.AlertTicket, error)
	// IncrementSuppressed 原子累加抑制计数（SQL 表达式自增，多节点并发 ingest 不互覆盖）
	IncrementSuppressed(ctx context.Context, id uint) error
	// ResolveByFingerprints 把命中指纹的 firing 工单置为 resolved（恢复检测），返回关单数
	ResolveByFingerprints(ctx context.Context, ingestChannelId uint, fingerprints []string, at time.Time) (int64, error)
	// FindFiringWithEscalation 取配置了升级链的 firing 工单（到期判断在调用方做）
	FindFiringWithEscalation(ctx context.Context) ([]*models.AlertTicket, error)
	// ListByFilter 运维面查询（status/source 过滤 + 分页；非 admin 仅本人）
	ListByFilter(ctx context.Context, status, source string, page, pageSize int, uid, role string) ([]*models.AlertTicket, int64, error)
	// DeleteResolvedBefore 批量删除 before 之前的 resolved 工单（保留期清理）
	DeleteResolvedBefore(ctx context.Context, before time.Time, limit int) (int64, error)
}

type AgentSessionRepository interface {
	Create(ctx context.Context, s *models.AgentSession) error
	Update(ctx context.Context, s *models.AgentSession) error
	FindById(ctx context.Context, id uint) (*models.AgentSession, error)
	FindBySessionId(ctx context.Context, sessionId string) (*models.AgentSession, error)
	// FindBySessionIdAndUid 按会话 ID + 归属人查询（agent 侧回传 API 的 scope 隔离）
	FindBySessionIdAndUid(ctx context.Context, sessionId, uid string) (*models.AgentSession, error)
	// ListDueForReminder 取待提醒的会话（ReminderWorthy 且未 ack），到期判断在调用方做
	FindDueForReminder(ctx context.Context) ([]*models.AgentSession, error)
	// DeleteFinishedBefore 批量删除 before 之前的终态（done/error）会话（保留期清理）
	DeleteFinishedBefore(ctx context.Context, before time.Time, limit int) (int64, error)
	// ListByFilter 管理端查询（agent/state/priority 过滤 + 分页；非 admin 仅本人）
	ListByFilter(ctx context.Context, agent, state, priority string, page, pageSize int, uid, role string) ([]*models.AgentSession, int64, error)
}

type InboxRepository interface {
	Create(ctx context.Context, item *models.InboxItem) error
	List(ctx context.Context, f InboxFilter) ([]*models.InboxItem, int64, error)
	UnreadCount(ctx context.Context, uid, role string) (int64, error)
	// UnreadCountAll 全用户未读合计（指标暴露用，不加 scope）
	UnreadCountAll(ctx context.Context) (int64, error)
	MarkRead(ctx context.Context, uid, role string, ids []uint, all bool) (int64, error)
	ListDueForDigest(ctx context.Context, uid string, since time.Time, limit int) ([]*models.InboxItem, error)
	MarkDigested(ctx context.Context, ids []uint, at time.Time) error
	// DeleteDigestedReadBefore 批量删除 before 之前已消化且已读的收件箱行（保留期清理）
	DeleteDigestedReadBefore(ctx context.Context, before time.Time, limit int) (int64, error)
}

type SubscriberRepository interface {
	Create(ctx context.Context, s *models.Subscriber) error
	Update(ctx context.Context, s *models.Subscriber) error
	Delete(ctx context.Context, id uint) error
	FindById(ctx context.Context, id uint) (*models.Subscriber, error)
	FindByUid(ctx context.Context, uid string) (*models.Subscriber, error)
	FindByUids(ctx context.Context, uids []string) ([]*models.Subscriber, error)
	ListByScope(ctx context.Context, uid, role string) ([]*models.Subscriber, error)
	CountByUid(ctx context.Context, uid string, excludeID uint) (int64, error)
}

type ApiKeyRepository interface {
	Create(ctx context.Context, k *models.ApiKey) error
	Update(ctx context.Context, k *models.ApiKey) error
	Delete(ctx context.Context, id uint) error
	FindById(ctx context.Context, id uint) (*models.ApiKey, error)
	FindByIdAndScope(ctx context.Context, id uint, uid, role string) (*models.ApiKey, error)
	ListByScope(ctx context.Context, uid, role string) ([]*models.ApiKey, error)
	// FindByPrefix 认证查找：按 key 前缀定位候选（前缀有索引），命中后由调用方做常数时间哈希比对
	FindByPrefix(ctx context.Context, prefix string) ([]*models.ApiKey, error)
}

// ─── RepoContainer 聚合所有 Repository ────────────────────────────────────────

type RepoContainer struct {
	Channel     ChannelRepository
	MsgTemplate MsgTemplateRepository
	TaskTimer   TaskTimerRepository
	SendLog     SendLogRepository
	BotType     BotTypeRepository
	AuditLog    AuditLogRepository
	AlertTicket AlertTicketRepository
	AgentSess   AgentSessionRepository
	Inbox       InboxRepository
	Subscriber  SubscriberRepository
	ApiKey      ApiKeyRepository
}

var Default *RepoContainer
