package mysql

import (
	"context"
	"strings"

	logx "github.com/oekit/logx"
	"gorm.io/gorm"
)

// MigrateJSONCols JSON 列迁移前置的数据修复：五列历史空写为 ”（非法 JSON），
// gormx#80 收编后列类型将随 AutoMigrate 升级为 json/jsonb——” 行会让 MySQL 的
// MODIFY 报 Invalid JSON text、PG 变体需手工 ALTER USING，先归一为 NULL。
// （表不存在时静默跳过——首启库没有存量行。）
func MigrateJSONCols(db *gorm.DB) {
	fixes := []struct{ table, column string }{
		{"agent_session", "target_channel_ids"},
		{"agent_session", "escalate_channel_ids"},
		{"alert_ticket", "escalate_channel_ids"},
		{"subscriber", "channels"},
		{"subscriber", "sources"},
	}
	for _, f := range fixes {
		if !db.Migrator().HasTable(f.table) {
			continue // 首启库没有存量行，静默跳过
		}
		// 列已升级为 json/jsonb 后不能再与 '' 比较（MySQL 报 Invalid JSON text、
		// PG 报 invalid input syntax for type json）——升级完成后的启动直接跳过。
		if isJSONColumn(db, f.table, f.column) {
			continue
		}
		res := db.Table(f.table).Where(f.column+" = ''").Update(f.column, gorm.Expr("NULL"))
		if res.Error != nil {
			logx.CtxWarnf(context.Background(), "[MigrateJSONCols] normalize %s.%s failed: %v", f.table, f.column, res.Error)
		} else if res.RowsAffected > 0 {
			logx.CtxInfof(context.Background(), "[MigrateJSONCols] normalized %d '' rows in %s.%s",
				res.RowsAffected, f.table, f.column)
		}
	}
}

// isJSONColumn 判定列类型已是 json/jsonb（MySQL/PG 原生 JSON；SQLite 仍是 TEXT）。
func isJSONColumn(db *gorm.DB, table, column string) bool {
	types, err := db.Migrator().ColumnTypes(table)
	if err != nil {
		return false // 探测失败按未升级处理：更新失败只告警，不阻断启动
	}
	for _, ct := range types {
		if ct.Name() != column {
			continue
		}
		return strings.Contains(strings.ToLower(ct.DatabaseTypeName()), "json")
	}
	return false
}
