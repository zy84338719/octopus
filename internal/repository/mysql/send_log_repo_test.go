package mysql

import (
	"context"
	"testing"
	"time"

	"github.com/zy84338719/octopus/internal/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupSendLogFixture(t *testing.T) *SendLogRepo {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	assert.Nil(t, err)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	assert.Nil(t, AutoMigrate(db))
	SetDB(db)
	return NewSendLogRepo()
}

// TestDeleteFinishedBefore 验证保留期清理 SQL（派生表包装——MySQL 1093 workaround，
// 须在三方言同形；此处以 SQLite 在进程内验证语义：终态删、pending/sending 留、limit 生效）
func TestDeleteFinishedBefore(t *testing.T) {
	repo := setupSendLogFixture(t)
	ctx := context.Background()

	recent := time.Now()

	rows := []models.SendLog{
		{Status: models.SendStatusSuccess},
		{Status: models.SendStatusFailed},
		{Status: models.SendStatusPending},
		{Status: models.SendStatusSending},
		{Status: models.SendStatusSuccess},
	}
	for i := range rows {
		assert.Nil(t, repo.Create(ctx, &rows[i]))
	}
	// 前 4 行拨到 48h 前（CreatedAt/UpdatedAt 是 gorm.Model 提升字段，字面量里赋值语法受限，建后回填）
	old := time.Now().Add(-48 * time.Hour)
	assert.Nil(t, repo.conn().WithContext(ctx).Model(&models.SendLog{}).
		Where("id <= ?", rows[3].ID).
		Updates(map[string]interface{}{"created_at": old, "updated_at": old}).Error)

	// limit=2：只删最旧的两条终态行（success+failed），pending/sending/新终态行不动
	n, err := repo.DeleteFinishedBefore(ctx, recent, 2)
	assert.Nil(t, err)
	assert.Equal(t, int64(2), n)

	var remain []models.SendLog
	assert.Nil(t, repo.conn().WithContext(ctx).Find(&remain).Error)
	assert.Len(t, remain, 3)
	statuses := map[string]bool{}
	for _, r := range remain {
		statuses[r.Status] = true
	}
	// 确定语义：pending/sending 不是候选，必然存活；终态行中删哪 2 条取决于
	// 子查询返回顺序（无 ORDER BY，方言各异），不断言具体身份
	assert.True(t, statuses[models.SendStatusPending], "pending 永不清理")
	assert.True(t, statuses[models.SendStatusSending], "sending 永不清理")
}
