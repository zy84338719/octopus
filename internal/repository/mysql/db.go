package mysql

import (
	"github.com/oekit/gormx"
	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
)

var DB *gorm.DB

func SetDB(db *gorm.DB) {
	DB = db
}

// deleteHardBySubquery 保留期清扫专用的硬删除：`DELETE ... WHERE column IN (子查询)`
// 走 Unscoped（绕开 GORM 软删），方言 1093 派生表包装仍由 gormx.SubqueryIn 承担。
//
// 为什么必须硬删：send_log/agent_session/alert_ticket/inbox_item 都内嵌
// gorm.Model，默认 Delete 只写 deleted_at——行永远留在表里，磁盘不回收；
// 更糟的是唯一索引不区分软删：agent_session.session_id、
// alert_ticket(ingest_channel_id, fingerprint)、send_log(idempotency_key, channel_id)
// 会被软删行永久占位，保留期过后同 session/同指纹/同幂等键无法再插入
// （告警工单 upsert 撞唯一索引后回表又查不到软删行，静默丢单）。
func deleteHardBySubquery(db *gorm.DB, model any, column string, sub *gorm.DB) *gorm.DB {
	return gormx.SubqueryIn(db.Unscoped(), column, sub).Delete(model)
}

func ApplyScope(db *gorm.DB, uid, role string) *gorm.DB {
	if role == "admin" {
		return db
	}
	return db.Where("uid = ?", uid)
}

// ApplyScopeOrBuiltin 作用域过滤，且内置行（builtinCol=1，如内置模板）对所有人只读可见
func ApplyScopeOrBuiltin(db *gorm.DB, uid, role, builtinCol string) *gorm.DB {
	if role == "admin" {
		return db
	}
	return db.Where(builtinCol+" = ? OR uid = ?", true, uid)
}

func ApplyScopeWithSystem(db *gorm.DB, uid, role string) *gorm.DB {
	if role == "admin" {
		return db
	}
	return db.Where("is_system = ? OR uid = ?", true, uid)
}

func Paginate(db *gorm.DB, page, pageSize int) (total int64, q *gorm.DB) {
	db.Count(&total)
	if pageSize > 0 {
		q = db.Limit(pageSize).Offset(pageSize * (page - 1))
	} else {
		q = db
	}
	return
}

// AutoMigrate 自动迁移所有表。json 列（gormx#80 JSONSlice）升级前的存量
// ” 行先归一为 NULL——MySQL 的 MODIFY 对 ” 报 Invalid JSON text
func AutoMigrate(db *gorm.DB) error {
	MigrateJSONCols(db)
	if err := db.AutoMigrate(
		&models.BotType{},
		&models.TaskTimer{},
		&models.SendLog{},
		&models.MsgTemplate{},
		&models.AuditLog{},
		&models.Channel{},
		&models.AlertTicket{},
		&models.AgentSession{},
		&models.InboxItem{},
		&models.Subscriber{},
		&models.ApiKey{},
	); err != nil {
		return err
	}
	// 旧版本保留期清扫用软删：历史软删行仍占唯一索引且不回收磁盘。
	// 迁移后做一次分批硬删清理（四表软删只可能来自清扫路径）。
	return PurgeSoftDeletedRows(db)
}

// purgeSoftDeletedBatch 单批硬删行数（避免启动期长事务/大锁）。
const purgeSoftDeletedBatch = 500

// PurgeSoftDeletedRows 硬删四张保留期表的历史软删行。
// 仅用于清理旧清扫实现留下的 deleted_at 行；新清扫已直接硬删。
func PurgeSoftDeletedRows(db *gorm.DB) error {
	targets := []any{
		&models.SendLog{},
		&models.InboxItem{},
		&models.AgentSession{},
		&models.AlertTicket{},
	}
	for _, m := range targets {
		for {
			sub := db.Unscoped().Model(m).Select("id").
				Where("deleted_at IS NOT NULL").Limit(purgeSoftDeletedBatch)
			res := deleteHardBySubquery(db, m, "id", sub)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				break
			}
		}
	}
	return nil
}
