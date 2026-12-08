package mysql

import (
	"context"

	logx "github.com/oekit/logx"
	"gorm.io/gorm"
)

func MigrateUidTeamId(db *gorm.DB) {
	tables := []string{"bot_type", "task_timer", "msg_template", "send_log"}
	for _, table := range tables {
		result := db.Table(table).Where("uid = '' OR uid IS NULL").Update("uid", "default")
		if result.Error != nil {
			logx.CtxWarnf(context.Background(), "[MigrateUidTeamId] update %s failed: %v", table, result.Error)
		} else if result.RowsAffected > 0 {
			logx.CtxInfof(context.Background(), "[MigrateUidTeamId] updated %d rows in %s", result.RowsAffected, table)
		}
	}
}
