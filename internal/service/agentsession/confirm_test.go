package agentsession

import (
	"context"
	"testing"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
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
		AgentSess: repomysql.NewAgentSessionRepo(),
	}
	t.Cleanup(func() { repository.Default = nil })
	return NewService()
}

func waitSession(uid string) *models.AgentSession {
	return &models.AgentSession{
		SessionId:      "sess-confirm-1",
		Agent:          "zcode",
		State:          models.AgentSessionWaitingPermission,
		Priority:       "urgent",
		ReminderWorthy: true,
		Uid:            uid,
	}
}

func TestConfirmStateTransitions(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	// ok：waiting_permission → running，提醒停止
	s1 := waitSession("user-a")
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s1))
	msg, err := svc.Confirm(ctx, s1.ID, "ok", "", "user-a", "")
	assert.Nil(t, err)
	assert.Contains(t, msg, "已确认")
	got, _ := svc.repo.AgentSess.FindById(ctx, s1.ID)
	assert.Equal(t, models.AgentSessionRunning, got.State)
	assert.False(t, got.ReminderWorthy)
	assert.Equal(t, "user-a", got.AckedBy)

	// deny：终结 + 原因落库
	s2 := waitSession("user-a")
	s2.SessionId = "sess-confirm-2"
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s2))
	msg, err = svc.Confirm(ctx, s2.ID, "deny", "改动太危险", "user-a", "")
	assert.Nil(t, err)
	assert.Contains(t, msg, "改动太危险")
	got, _ = svc.repo.AgentSess.FindById(ctx, s2.ID)
	assert.Equal(t, models.AgentSessionDone, got.State)
	assert.Equal(t, "改动太危险", got.AckReason)

	// done：终结
	s3 := waitSession("user-a")
	s3.SessionId = "sess-confirm-3"
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s3))
	_, err = svc.Confirm(ctx, s3.ID, "done", "", "user-a", "")
	assert.Nil(t, err)
	got, _ = svc.repo.AgentSess.FindById(ctx, s3.ID)
	assert.Equal(t, models.AgentSessionDone, got.State)
}

func TestConfirmScopeIsolation(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	s := waitSession("user-a")
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s))

	// 他人确认 → 403
	_, err := svc.Confirm(ctx, s.ID, "ok", "", "user-b", "")
	assert.NotNil(t, err)
	assert.Contains(t, err.Error(), "归属自己")

	// admin 可确认任何人的会话
	_, err = svc.Confirm(ctx, s.ID, "ok", "", "ops-admin", "admin")
	assert.Nil(t, err)

	// 不存在的会话
	_, err = svc.Confirm(ctx, 99999, "ok", "", "ops-admin", "admin")
	assert.NotNil(t, err)

	// 非法动作
	s4 := waitSession("user-a")
	s4.SessionId = "sess-confirm-4"
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s4))
	_, err = svc.Confirm(ctx, s4.ID, "bogus", "", "user-a", "")
	assert.NotNil(t, err)
}

// TestAckForAgent agent 侧回传查询（P2.4 后半）：
// 未确认 ack=nil；确认后动作/操作人/原因齐全；scope 严格按 uid 隔离。
func TestAckForAgent(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	s := waitSession("user-a")
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, s))

	// 未确认：ack=nil，状态透出
	res, err := svc.Ack(ctx, "sess-confirm-1", "user-a")
	assert.Nil(t, err)
	assert.Nil(t, res.Ack)
	assert.Equal(t, models.AgentSessionWaitingPermission, res.State)

	// 他人（非归属人）查询 → 404 语义（scope 隔离，不泄露存在性）
	_, err = svc.Ack(ctx, "sess-confirm-1", "user-b")
	assert.NotNil(t, err)

	// IM 侧确认后：动作/操作人可拉取
	_, err = svc.Confirm(ctx, s.ID, "deny", "风险太高", "user-a", "")
	assert.Nil(t, err)
	res, err = svc.Ack(ctx, "sess-confirm-1", "user-a")
	assert.Nil(t, err)
	assert.NotNil(t, res.Ack)
	assert.Equal(t, "deny", res.Ack.Action)
	assert.Equal(t, "user-a", res.Ack.By)
	assert.Equal(t, "风险太高", res.Ack.Reason)
	assert.True(t, res.Ack.At > 0)

	// 空 session_id
	_, err = svc.Ack(ctx, "", "user-a")
	assert.NotNil(t, err)

	// 不存在的会话
	_, err = svc.Ack(ctx, "no-such-session", "user-a")
	assert.NotNil(t, err)
}

// TestListScope 会话列表非 admin 仅本人；admin 全量。
func TestListScope(t *testing.T) {
	svc := setupFixture(t)
	ctx := context.Background()

	a := waitSession("user-a")
	a.SessionId = "sess-list-a"
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, a))
	b := waitSession("user-b")
	b.SessionId = "sess-list-b"
	assert.Nil(t, svc.repo.AgentSess.Create(ctx, b))

	items, total, err := svc.List(ctx, "", "", "", 1, 20, "user-a", "user")
	assert.Nil(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, items, 1)
	assert.Equal(t, a.ID, items[0].ID)

	_, total, err = svc.List(ctx, "", "", "", 1, 20, "user-b", "user")
	assert.Nil(t, err)
	assert.Equal(t, int64(1), total)

	_, total, err = svc.List(ctx, "", "", "", 1, 20, "admin", "admin")
	assert.Nil(t, err)
	assert.Equal(t, int64(2), total)
}
