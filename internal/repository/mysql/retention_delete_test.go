package mysql_test

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"github.com/oekit/pkg/ptrx"

	"github.com/zy84338719/octopus/internal/models"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestRetentionDeleteIsHard 保留期清扫必须物理删除：软删只写 deleted_at，
// 行永远留在表里（磁盘不回收），且唯一索引被占位。
func TestRetentionDeleteIsHard(t *testing.T) {
	db, _ := testdb.Setup(t)
	repo := repomysql.NewSendLogRepo(db)
	ctx := context.Background()

	lg := &models.SendLog{
		ChannelId:      1,
		Status:         models.SendStatusSuccess,
		IdempotencyKey: ptrx.Of("order-1"),
	}
	lg.CreatedAt = time.Now().AddDate(0, 0, -30)
	assert.Nil(t, db.Create(lg).Error)

	n, err := repo.DeleteFinishedBefore(ctx, time.Now().AddDate(0, 0, -7), 100)
	assert.Nil(t, err)
	assert.DeepEqual(t, int64(1), n)

	var total int64
	assert.Nil(t, db.Unscoped().Model(&models.SendLog{}).Count(&total).Error)
	assert.DeepEqual(t, int64(0), total)
}

// TestRetentionDeleteFreesTicketFingerprint 工单保留期清扫后，同指纹新告警必须
// 能重新建单（唯一索引 idx_alertticket_fp 不被软删行占位）。
func TestRetentionDeleteFreesTicketFingerprint(t *testing.T) {
	db, _ := testdb.Setup(t)
	repo := repomysql.NewAlertTicketRepo(db)
	ctx := context.Background()

	resolved := &models.AlertTicket{
		IngestChannelId: 1,
		Fingerprint:     "fp-1",
		Status:          models.AlertTicketStatusResolved,
	}
	resolved.CreatedAt = time.Now().AddDate(0, 0, -30)
	assert.Nil(t, db.Create(resolved).Error)

	n, err := repo.DeleteResolvedBefore(ctx, time.Now().AddDate(0, 0, -7), 100)
	assert.Nil(t, err)
	assert.DeepEqual(t, int64(1), n)

	if err := repo.Create(ctx, &models.AlertTicket{
		IngestChannelId: 1,
		Fingerprint:     "fp-1",
		Status:          models.AlertTicketStatusFiring,
	}); err != nil {
		t.Fatalf("软删行占位会让同指纹重新建单撞唯一索引: %v", err)
	}
}

// TestPurgeSoftDeletedRows 旧版本清扫留下的软删行在启动迁移后被物理清除。
func TestPurgeSoftDeletedRows(t *testing.T) {
	db, _ := testdb.Setup(t)

	lg := &models.SendLog{ChannelId: 1, Status: models.SendStatusSuccess}
	assert.Nil(t, db.Create(lg).Error)
	assert.Nil(t, db.Delete(lg).Error) // 模拟旧清扫的软删

	var before int64
	assert.Nil(t, db.Unscoped().Model(&models.SendLog{}).Count(&before).Error)
	assert.DeepEqual(t, int64(1), before)

	assert.Nil(t, repomysql.PurgeSoftDeletedRows(db))

	var after int64
	assert.Nil(t, db.Unscoped().Model(&models.SendLog{}).Count(&after).Error)
	assert.DeepEqual(t, int64(0), after)
}
