package task

// P3.2 digest 模式测试：窗口内未消化站内通知聚合发送 + 标记消化 + 空跑语义

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"gorm.io/gorm"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/testdb"
)

// fakeAdapter 测试假适配器（与 engine 包测试同款思路）
type fakeAdapter struct {
	fail  bool
	calls int
}

func (f *fakeAdapter) Type() string                                { return "task_test" }
func (f *fakeAdapter) ValidateConfig(map[string]interface{}) error { return nil }
func (f *fakeAdapter) Send(ctx context.Context, ch adapter.ChannelView, content, msgType string) (*adapter.ChannelSendResult, error) {
	f.calls++
	if f.fail {
		return &adapter.ChannelSendResult{StatusCode: 500}, errors.New("boom")
	}
	return &adapter.ChannelSendResult{StatusCode: 200}, nil
}

func setupDigestFixture(t *testing.T) (*gorm.DB, *fakeAdapter) {
	t.Helper()
	db, _ := testdb.Setup(t)

	fake := &fakeAdapter{}
	adapter.RegisterChannelAdapter("task_test", fake)

	// Dispatcher 与适配器注册表
	engine.DefaultDispatcher = engine.NewChannelDispatcher(repository.Default)
	return db, fake
}

func TestDigest_ExecuteAggregatesAndMarks(t *testing.T) {
	db, fake := setupDigestFixture(t)

	uid := "user-1"
	task := &models.TaskTimer{
		Name:              "日报",
		JobKey:            "digest-1",
		Status:            "启用",
		HolidayTactics:    "不操作",
		TemplateId:        1,
		ChannelId:         2,
		DigestWindowHours: 24,
		Uid:               uid,
	}

	tmpl := &models.MsgTemplate{Name: "摘要", TemplateContent: "共 {{.digestCount}} 条：\n{{.digestItems}}", Uid: uid}
	assert.Nil(t, db.Create(tmpl).Error)
	ch := &models.Channel{Name: "通道", Type: "task_test", Config: `{}`, Status: 1, Uid: uid}
	assert.Nil(t, db.Create(ch).Error)
	task.TemplateId = tmpl.ID
	task.ChannelId = ch.ID

	// 三条待消化通知
	for _, title := range []string{"事件A", "事件B", "事件C"} {
		assert.Nil(t, repository.Default.Inbox.Create(context.Background(), &models.InboxItem{
			Uid: uid, Source: "agent", Title: title, Content: "body", Priority: models.PriorityInfo,
			IngestChannelId: 9, IngestChannelName: "x",
		}))
	}

	executed, err := Execute(context.Background(), task)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, executed)
	assert.DeepEqual(t, 1, fake.calls)

	// 全部标记消化
	items, err := repository.Default.Inbox.ListDueForDigest(context.Background(), uid, time.Now().Add(-24*time.Hour), 100)
	assert.Nil(t, err)
	assert.DeepEqual(t, 0, len(items))
}

// TestDigest_SkipsDigested 已消化的不再重复聚合；失败不标记（下轮重聚合）
func TestDigest_FailureKeepsPending(t *testing.T) {
	db, fake := setupDigestFixture(t)

	uid := "user-2"
	task := &models.TaskTimer{
		Name: "日报", JobKey: "digest-2", Status: "启用", HolidayTactics: "不操作",
		DigestWindowHours: 24, Uid: uid,
	}
	tmpl := &models.MsgTemplate{Name: "摘要", TemplateContent: "共 {{.digestCount}} 条", Uid: uid}
	assert.Nil(t, db.Create(tmpl).Error)
	ch := &models.Channel{Name: "通道", Type: "task_test", Config: `{}`, Status: 1, Uid: uid}
	assert.Nil(t, db.Create(ch).Error)
	task.TemplateId = tmpl.ID
	task.ChannelId = ch.ID

	assert.Nil(t, repository.Default.Inbox.Create(context.Background(), &models.InboxItem{
		Uid: uid, Source: "agent", Title: "T", Content: "B", Priority: models.PriorityInfo,
	}))

	// 发送失败：不标记消化
	fake.fail = true
	_, err := Execute(context.Background(), task)
	if err == nil {
		t.Fatalf("expected send failure error")
	}
	items, _ := repository.Default.Inbox.ListDueForDigest(context.Background(), uid, time.Now().Add(-24*time.Hour), 100)
	assert.DeepEqual(t, 1, len(items))

	// 恢复后重跑：成功并消化
	fake.fail = false
	executed, err := Execute(context.Background(), task)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, executed)
	items, _ = repository.Default.Inbox.ListDueForDigest(context.Background(), uid, time.Now().Add(-24*time.Hour), 100)
	assert.DeepEqual(t, 0, len(items))
}

// TestDigest_EmptyRun 无待消化条目：空跑成功
func TestDigest_EmptyRun(t *testing.T) {
	db, fake := setupDigestFixture(t)

	uid := "user-3"
	task := &models.TaskTimer{
		Name: "日报", JobKey: "digest-3", Status: "启用", HolidayTactics: "不操作",
		DigestWindowHours: 24, Uid: uid,
	}
	tmpl := &models.MsgTemplate{Name: "摘要", TemplateContent: "共 {{.digestCount}} 条", Uid: uid}
	assert.Nil(t, db.Create(tmpl).Error)
	ch := &models.Channel{Name: "通道", Type: "task_test", Config: `{}`, Status: 1, Uid: uid}
	assert.Nil(t, db.Create(ch).Error)
	task.TemplateId = tmpl.ID
	task.ChannelId = ch.ID

	executed, err := Execute(context.Background(), task)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, executed)
	assert.DeepEqual(t, 0, fake.calls)
}
