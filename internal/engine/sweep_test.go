package engine

import (
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
)

// TestSweepLogs 保留期清理：只删超期终态行，pending 与未到期行不动
func TestSweepLogs(t *testing.T) {
	db := setupOutboxFixture(t)
	worker := newTestWorker(db)
	worker.LogRetentionDays = 7

	old := time.Now().AddDate(0, 0, -8)
	fresh := time.Now()
	mk := func(status string, at time.Time) *models.SendLog {
		lg := &models.SendLog{Status: status}
		lg.CreatedAt = at
		assert.Nil(t, db.Create(lg).Error)
		return lg
	}
	oldSuccess := mk(models.SendStatusSuccess, old)
	oldSuccess2 := mk(models.SendStatusSuccess, old)
	oldFailed := mk(models.SendStatusFailed, old)
	oldPending := mk(models.SendStatusPending, old)
	freshSuccess := mk(models.SendStatusSuccess, fresh)

	worker.sweepExpired(t.Context())

	var n int64
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id IN ?", []uint{oldSuccess.ID, oldSuccess2.ID, oldFailed.ID}).Count(&n).Error)
	assert.DeepEqual(t, int64(0), n)

	assert.Nil(t, db.Model(&models.SendLog{}).Where("id IN ?", []uint{oldPending.ID, freshSuccess.ID}).Count(&n).Error)
	assert.DeepEqual(t, int64(2), n)

	// 清扫间隔保护：紧接的第二轮不再执行（状态不变即通过）
	worker.sweepExpired(t.Context())
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id IN ?", []uint{oldPending.ID, freshSuccess.ID}).Count(&n).Error)
	assert.DeepEqual(t, int64(2), n)
}

// TestSweepLogsDisabled 未配置保留期（默认 0）时不清理
func TestSweepLogsDisabled(t *testing.T) {
	db := setupOutboxFixture(t)
	worker := newTestWorker(db)
	worker.LogRetentionDays = 0

	lg := &models.SendLog{Status: models.SendStatusSuccess}
	lg.CreatedAt = time.Now().AddDate(-1, 0, 0)
	assert.Nil(t, db.Create(lg).Error)

	worker.sweepExpired(t.Context())

	var n int64
	assert.Nil(t, db.Model(&models.SendLog{}).Where("id = ?", lg.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(1), n)
}

// TestSweepThreeTables 三表保留期：inbox（已消化+已读）/ agent_session（终态）/ alert_ticket（resolved）
// 各自按保留期清理，活跃行与未到期行不动
func TestSweepThreeTables(t *testing.T) {
	db := setupOutboxFixture(t)
	worker := newTestWorker(db)
	worker.InboxRetentionDays = 30
	worker.AgentSessionRetentionDays = 30
	worker.AlertTicketRetentionDays = 30

	old := time.Now().AddDate(0, 0, -31)

	// inbox：旧的已消化+已读 → 删；未消化/未读 → 留
	digestedRead := &models.InboxItem{Uid: "u1", Title: "t", Priority: models.PriorityInfo}
	digestedRead.CreatedAt = old
	assert.Nil(t, db.Create(digestedRead).Error)
	assert.Nil(t, db.Model(digestedRead).UpdateColumn("digested_at", old).Error)
	assert.Nil(t, db.Model(digestedRead).UpdateColumn("read_at", old).Error)

	undigested := &models.InboxItem{Uid: "u1", Title: "t", Priority: models.PriorityInfo}
	undigested.CreatedAt = old
	assert.Nil(t, db.Create(undigested).Error)

	// agent_session：旧的 done → 删；running → 留
	doneSess := &models.AgentSession{SessionId: "s-done", Agent: "zcode", State: models.AgentSessionDone, LastEventAt: old}
	assert.Nil(t, db.Create(doneSess).Error)
	runSess := &models.AgentSession{SessionId: "s-run", Agent: "zcode", State: models.AgentSessionRunning, LastEventAt: old}
	assert.Nil(t, db.Create(runSess).Error)

	// alert_ticket：旧的 resolved → 删；firing → 留（清理按 created_at 过滤）
	resolvedTicket := &models.AlertTicket{Fingerprint: "fp-r", Status: models.AlertTicketStatusResolved, FirstSeenAt: old, LastNotifiedAt: old}
	resolvedTicket.CreatedAt = old
	assert.Nil(t, db.Create(resolvedTicket).Error)
	firingTicket := &models.AlertTicket{Fingerprint: "fp-f", Status: models.AlertTicketStatusFiring, FirstSeenAt: old, LastNotifiedAt: old}
	firingTicket.CreatedAt = old
	assert.Nil(t, db.Create(firingTicket).Error)

	worker.sweepExpired(t.Context())

	var n int64
	assert.Nil(t, db.Model(&models.InboxItem{}).Where("id = ?", digestedRead.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(0), n)
	assert.Nil(t, db.Model(&models.InboxItem{}).Where("id = ?", undigested.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(1), n)

	assert.Nil(t, db.Model(&models.AgentSession{}).Where("id = ?", doneSess.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(0), n)
	assert.Nil(t, db.Model(&models.AgentSession{}).Where("id = ?", runSess.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(1), n)

	assert.Nil(t, db.Model(&models.AlertTicket{}).Where("id = ?", resolvedTicket.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(0), n)
	assert.Nil(t, db.Model(&models.AlertTicket{}).Where("id = ?", firingTicket.ID).Count(&n).Error)
	assert.DeepEqual(t, int64(1), n)
}
