package alertticket

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
)

func setupFixture(t *testing.T) *Service {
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
	assert.Nil(t, repomysql.AutoMigrate(db))
	repomysql.SetDB(db)
	repository.Default = &repository.RepoContainer{
		AlertTicket: repomysql.NewAlertTicketRepo(),
	}
	t.Cleanup(func() { repository.Default = nil })
	return NewService()
}

func TestResolve(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	firing := &models.AlertTicket{
		IngestChannelId: 1,
		Fingerprint:     "fp-1",
		Status:          models.AlertTicketStatusFiring,
		Title:           "HighCPU",
		FirstSeenAt:     time.Now(),
		LastNotifiedAt:  time.Now(),
		Uid:             "user-a",
	}
	assert.Nil(t, svc.repo.AlertTicket.Create(ctx, firing))

	// 非 admin 不能关他人的工单
	assert.NotNil(t, svc.Resolve(ctx, firing.ID, "误报", "user-b", "user"))

	// 手动关单：firing → resolved + 原因尾注
	assert.Nil(t, svc.Resolve(ctx, firing.ID, "误报", "user-a", "user"))
	got, err := svc.repo.AlertTicket.FindById(ctx, firing.ID)
	assert.Nil(t, err)
	assert.Equal(t, models.AlertTicketStatusResolved, got.Status)
	assert.NotNil(t, got.ResolvedAt)
	assert.Contains(t, got.Title, "人工关单：误报")

	// 已恢复的重复关单 → 400
	err = svc.Resolve(ctx, firing.ID, "again", "user-a", "user")
	assert.NotNil(t, err)

	// 不存在的工单 → 404
	err = svc.Resolve(ctx, 99999, "", "user-a", "user")
	assert.NotNil(t, err)
}

// TestList 过滤与分页
func TestList(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	for i, st := range []string{models.AlertTicketStatusFiring, models.AlertTicketStatusResolved, models.AlertTicketStatusFiring} {
		tk := &models.AlertTicket{
			IngestChannelId: 1,
			Fingerprint:     models.AlertTicketStatusFiring + string(rune('a'+i)) + st,
			Source:          "prometheus",
			Status:          st,
			FirstSeenAt:     time.Now(),
			LastNotifiedAt:  time.Now(),
			Uid:             "user-a",
		}
		assert.Nil(t, svc.repo.AlertTicket.Create(ctx, tk))
	}

	items, total, err := svc.List(ctx, models.AlertTicketStatusFiring, "prometheus", 1, 20, "user-a", "user")
	assert.Nil(t, err)
	assert.Equal(t, int64(2), total)
	assert.Equal(t, 2, len(items))

	items, total, err = svc.List(ctx, "", "", 1, 20, "user-a", "user")
	assert.Nil(t, err)
	assert.Equal(t, int64(3), total)
	assert.Equal(t, 3, len(items))

	// 非本人看不到；admin 全量
	_, total, err = svc.List(ctx, "", "", 1, 20, "user-b", "user")
	assert.Nil(t, err)
	assert.Equal(t, int64(0), total)
	_, total, err = svc.List(ctx, "", "", 1, 20, "admin", "admin")
	assert.Nil(t, err)
	assert.Equal(t, int64(3), total)
}
