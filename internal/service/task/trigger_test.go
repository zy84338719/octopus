package task

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
	servicecommon "github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestTriggerByTokenHashedIndex 触发凭证索引语义：sha256 哈希键 O(1) 定位、
// 只索引启用任务、空/未知 token 404，且索引失效后新建任务立即可见。
func TestTriggerByTokenHashedIndex(t *testing.T) {
	db, _ := testdb.Setup(t)
	svc := NewTaskService()
	svc.invalidateTokenIndex() // 进程级索引：测试起步清空，避免跨用例串味
	ctx := context.Background()

	enabled := &models.TaskTimer{
		Name: "启用任务", JobKey: "jk-enabled", Status: "启用",
		HolidayTactics: "不操作", TriggerToken: "tok-enabled-0001",
	}
	disabled := &models.TaskTimer{
		Name: "停用任务", JobKey: "jk-disabled", Status: "停用",
		HolidayTactics: "不操作", TriggerToken: "tok-disabled-0001",
	}
	assert.Nil(t, db.Create(enabled).Error)
	assert.Nil(t, db.Create(disabled).Error)

	got, err := svc.TriggerByToken(ctx, "tok-enabled-0001")
	assert.Nil(t, err)
	assert.DeepEqual(t, enabled.ID, got.ID)

	// 停用任务不进索引（旧行为：全量扫描也只匹配启用任务）
	if _, err := svc.TriggerByToken(ctx, "tok-disabled-0001"); !errors.Is(err, servicecommon.ErrNotFound) {
		t.Fatalf("disabled task should be not found, got %v", err)
	}
	if _, err := svc.TriggerByToken(ctx, "tok-unknown"); !errors.Is(err, servicecommon.ErrNotFound) {
		t.Fatalf("unknown token should be not found, got %v", err)
	}
	if _, err := svc.TriggerByToken(ctx, ""); !errors.Is(err, servicecommon.ErrNotFound) {
		t.Fatalf("empty token should be not found, got %v", err)
	}

	// 索引已缓存后新增启用任务：显式失效（Create/Update/Delete 路径）→ 立即可见
	another := &models.TaskTimer{
		Name: "新启用任务", JobKey: "jk-new", Status: "启用",
		HolidayTactics: "不操作", TriggerToken: "tok-enabled-0002",
	}
	assert.Nil(t, db.Create(another).Error)
	svc.invalidateTokenIndex()
	got, err = svc.TriggerByToken(ctx, "tok-enabled-0002")
	assert.Nil(t, err)
	assert.DeepEqual(t, another.ID, got.ID)
}

// TestTriggerByTokenDBErrorNotNotFound 索引构建失败必须上抛底层错误，而不是
// 伪装成 404 并缓存空索引（否则首次触发恰逢 DB 抖动会毒化后续全部回调）。
func TestTriggerByTokenDBErrorNotNotFound(t *testing.T) {
	db, _ := testdb.Setup(t)
	svc := NewTaskService()
	svc.invalidateTokenIndex()

	sqlDB, err := db.DB()
	assert.Nil(t, err)
	assert.Nil(t, sqlDB.Close())

	_, err = svc.TriggerByToken(context.Background(), "tok-enabled-0001")
	if err == nil || errors.Is(err, servicecommon.ErrNotFound) {
		t.Fatalf("DB failure should surface as error, got %v", err)
	}
}
