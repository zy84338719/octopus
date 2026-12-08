// Package testdb 测试夹具单源：临时 sqlite 库 + 全量迁移 + 全量仓储容器 + repository.Default 注入。
//
// 此前 11+ 个测试包各抄一份 30 行 fixture：sqlite 打开/迁移/SetDB/仓储容器字面量逐包复制，
// 且已经漂移——并发投递轮的 sqlite 并发写护栏（MaxOpenConns(1)）只落在 engine 一处，
// 其余包若引入并发 DB 访问会吃同样的 SQLITE_BUSY；完整容器字面量三处复制已有字段差
// （rpchandler 有 ApiKey，webhook/engine 没有——容器缺字段 = nil repo 被触达时才炸，静默潜伏）。
// 收敛后：护栏与容器清单只此一份，新表/新仓储字段只改一处。
//
// 限流桶复位/Dispatcher 发布/适配器注册等 engine 侧关注点不在此包（各包 fixture 薄壳自理），
// 本包只管「库 + 仓储」这一层。
package testdb

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
)

// Setup 标准测试库：临时 sqlite + 全量 AutoMigrate + SetDB + 全量仓储容器注入
// repository.Default（测试结束还原既有值并关库）。
//
// 护栏：MaxOpenConns(1)——glebarez 驱动默认无 busy_timeout，第二个写连接立刻
// SQLITE_BUSY（并发投递轮坐实：生产 sqlite 靠 DSN pragma，测试库必须显式串行化）。
func Setup(t *testing.T) (*gorm.DB, *repository.RepoContainer) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)

	if err := repomysql.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	repomysql.SetDB(db)

	orig := repository.Default
	repository.Default = FullRepo()
	t.Cleanup(func() {
		repository.Default = orig
	})
	return db, repository.Default
}

// FullRepo 全量仓储容器（字面量单源）：字段清单对齐生产 svc 装配——
// 测试容器缺字段 = nil repo 被触达时才炸，静默潜伏。
func FullRepo() *repository.RepoContainer {
	return &repository.RepoContainer{
		Channel:     repomysql.NewChannelRepo(),
		MsgTemplate: repomysql.NewMsgTemplateRepo(),
		TaskTimer:   repomysql.NewTaskTimerRepo(),
		SendLog:     repomysql.NewSendLogRepo(),
		BotType:     repomysql.NewBotTypeRepo(),
		AuditLog:    repomysql.NewAuditLogRepo(),
		AlertTicket: repomysql.NewAlertTicketRepo(),
		AgentSess:   repomysql.NewAgentSessionRepo(),
		Inbox:       repomysql.NewInboxRepo(),
		Subscriber:  repomysql.NewSubscriberRepo(),
		ApiKey:      repomysql.NewApiKeyRepo(),
	}
}
