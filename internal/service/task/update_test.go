package task

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	octopus_task "github.com/zy84338719/octopus/biz/model/octopus_task"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestUpdatePersistsZeroValues 任务更新必须能落零值：digest_window_hours 关回 0、
// variables/special_data 清空。结构体 Updates 会跳过零值，改为显式字段 map。
func TestUpdatePersistsZeroValues(t *testing.T) {
	db, _ := testdb.Setup(t)
	ctx := context.Background()

	ch := &models.Channel{Name: "c", Type: "webhook", Status: 1, Config: "{}", Uid: "user-a"}
	assert.Nil(t, db.Create(ch).Error)
	tmpl := &models.MsgTemplate{Name: "t", TemplateContent: "hi", Uid: "user-a"}
	assert.Nil(t, db.Create(tmpl).Error)
	task := &models.TaskTimer{
		Name: "old", JobKey: "jk", Status: "启用", HolidayTactics: "不操作",
		TemplateId: tmpl.ID, ChannelId: ch.ID, Variables: "v=1", SpecialData: "s",
		DigestWindowHours: 24, Uid: "user-a", TriggerToken: "tok",
	}
	assert.Nil(t, db.Create(task).Error)

	svc := NewTaskService()
	name, status, holiday := "new", "启用", "不操作"
	vars, special := "", "s2"
	var digest int64 = 0
	tid, cid := int64(tmpl.ID), int64(ch.ID)
	req := &octopus_task.TaskUpdateReq{
		ID: int64(task.ID), Name: &name, Status: &status, HolidayTactics: &holiday,
		Variables: &vars, SpecialData: &special, DigestWindowHours: &digest,
		TemplateId: &tid, ChannelId: &cid,
	}
	assert.Nil(t, svc.Update(ctx, req, "user-a", "user"))

	got, err := svc.repo.TaskTimer.FindById(ctx, task.ID)
	assert.Nil(t, err)
	assert.DeepEqual(t, "new", got.Name)
	assert.DeepEqual(t, 0, got.DigestWindowHours)
	assert.DeepEqual(t, "", got.Variables)
	assert.DeepEqual(t, "s2", got.SpecialData)

	// 未提供的字段保持原值（不能把 SpecialData 清掉）
	name2 := "new2"
	req2 := &octopus_task.TaskUpdateReq{ID: int64(task.ID), Name: &name2, TemplateId: &tid, ChannelId: &cid}
	assert.Nil(t, svc.Update(ctx, req2, "user-a", "user"))
	got, err = svc.repo.TaskTimer.FindById(ctx, task.ID)
	assert.Nil(t, err)
	assert.DeepEqual(t, "s2", got.SpecialData)
	assert.DeepEqual(t, "", got.Variables)
}
