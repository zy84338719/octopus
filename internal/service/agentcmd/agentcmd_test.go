package agentcmd

import (
	"context"
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
)

// ApplyConfirm 状态机语义（状态迁移/ack 元数据/LastAckAction 映射）已在
// internal/service/agentsession/confirm_test.go 经服务层全覆盖；
// 本文件只测 Handle 的 IM 文本指令解析层（agentsession 不经过这里）。

func setupFixture(t *testing.T) *repository.RepoContainer {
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
	return &repository.RepoContainer{
		AgentSess: repomysql.NewAgentSessionRepo(),
	}
}

func TestHandleNotCommand(t *testing.T) {
	repo := setupFixture(t)
	ctx := context.Background()

	for _, text := range []string{"", "   ", "早上好", "OK_1", "look 3", "okay 3", "ok！"} {
		handled, reply := Handle(ctx, repo, "alice", text)
		assert.False(t, handled, "text %q 不应被当作指令", text)
		assert.Equal(t, "", reply)
	}
}

// 大小写不敏感：OK/Deny/DONE 都是指令（但仅限整词匹配首个字段）
func TestHandleCaseInsensitive(t *testing.T) {
	repo := setupFixture(t)

	handled, reply := Handle(context.Background(), repo, "alice", "OK")
	assert.True(t, handled)
	assert.Contains(t, reply, "用法")

	handled, _ = Handle(context.Background(), repo, "alice", "DONE")
	assert.True(t, handled)

	handled, _ = Handle(context.Background(), repo, "alice", "deny")
	assert.True(t, handled)
}

func TestHandleUsageAndBadID(t *testing.T) {
	repo := setupFixture(t)
	ctx := context.Background()

	handled, reply := Handle(ctx, repo, "alice", "ok")
	assert.True(t, handled)
	assert.Contains(t, reply, "用法")

	handled, reply = Handle(ctx, repo, "alice", "deny abc 原因")
	assert.True(t, handled)
	assert.Contains(t, reply, "不合法")

	handled, reply = Handle(ctx, repo, "alice", "done 0")
	assert.True(t, handled)
	assert.Contains(t, reply, "不合法")
}

func TestHandleSessionNotFound(t *testing.T) {
	repo := setupFixture(t)

	handled, reply := Handle(context.Background(), repo, "alice", "ok 999")
	assert.True(t, handled)
	assert.Contains(t, reply, "未找到会话 #999")
}

func TestDisplayFrom(t *testing.T) {
	assert.Equal(t, "匿名", DisplayFrom(""))
	assert.Equal(t, "alice", DisplayFrom("alice"))
}

// TestHandleInChannelScope IM 指令必须来自会话实际通知过的机器人通道：
// 别的 bot 群用顺序 ID 不能确认/拒绝他人会话，且回执不泄露存在性。
func TestHandleInChannelScope(t *testing.T) {
	repo := setupFixture(t)
	ctx := context.Background()

	sess := &models.AgentSession{
		SessionId:        "sess-scope-1",
		State:            models.AgentSessionWaitingPermission,
		ReminderWorthy:   true,
		TargetChannelIds: []uint{7},
	}
	assert.Nil(t, repo.AgentSess.Create(ctx, sess))

	// 错误机器人通道：按不存在处理，状态不变
	handled, reply := HandleInChannel(ctx, repo, 8, "alice", fmt.Sprintf("ok %d", sess.ID))
	assert.True(t, handled)
	assert.Contains(t, reply, "未找到会话")
	got, err := repo.AgentSess.FindById(ctx, sess.ID)
	assert.Nil(t, err)
	assert.Equal(t, models.AgentSessionWaitingPermission, got.State)

	// 正确通道：确认成功
	handled, reply = HandleInChannel(ctx, repo, 7, "alice", fmt.Sprintf("ok %d", sess.ID))
	assert.True(t, handled)
	assert.Contains(t, reply, "已确认")
	got, err = repo.AgentSess.FindById(ctx, sess.ID)
	assert.Nil(t, err)
	assert.Equal(t, models.AgentSessionRunning, got.State)
}
