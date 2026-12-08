package engine

// 保留期清扫：按配置天数批量清理超期数据（各保留期默认 0 = 永久保留）。
// 覆盖 send_log（终态行）/ inbox_item（已消化且已读行）/ agent_session（终态会话）/
// alert_ticket（resolved 工单）四表；挂在 outbox Tick 上，每小时至多一轮。

import (
	"context"
	"time"
)

// logSweepInterval 保留期清扫的最小间隔（Tick 每 2s 一次，清扫不必跟着跑）
const logSweepInterval = time.Hour

// logSweepBatch 单批清理行数（大表分批推进，单轮至多 20 批防长事务）
const (
	logSweepBatch      = 500
	logSweepMaxBatches = 20
)

// sweepExpired 清理超过保留期的过期数据（各保留期 <= 0 时对应表不清理）。
func (w *OutboxWorker) sweepExpired(ctx context.Context) {
	now := time.Now()
	if !w.lastLogSweep.IsZero() && now.Sub(w.lastLogSweep) < logSweepInterval {
		return
	}
	w.lastLogSweep = now

	tables := []struct {
		name  string
		days  int
		sweep func(ctx context.Context, cutoff time.Time, limit int) (int64, error)
	}{
		{"send_log", w.LogRetentionDays, w.repo.SendLog.DeleteFinishedBefore},
		{"inbox_item", w.InboxRetentionDays, w.repo.Inbox.DeleteDigestedReadBefore},
		{"agent_session", w.AgentSessionRetentionDays, w.repo.AgentSess.DeleteFinishedBefore},
		{"alert_ticket", w.AlertTicketRetentionDays, w.repo.AlertTicket.DeleteResolvedBefore},
	}
	for _, t := range tables {
		if t.days <= 0 {
			continue
		}
		w.sweepTable(ctx, t.name, t.days, t.sweep)
	}
}

// sweepTable 单表批量清理：分批推进直至清空或达到单轮批数上限（防长事务）。
// 中途出错保留已清理量并照常汇总打日志，下轮继续。
func (w *OutboxWorker) sweepTable(ctx context.Context, table string, days int, del func(ctx context.Context, cutoff time.Time, limit int) (int64, error)) {
	cutoff := time.Now().AddDate(0, 0, -days)
	var total int64
	for i := 0; i < logSweepMaxBatches; i++ {
		n, err := del(ctx, cutoff, logSweepBatch)
		if err != nil {
			outboxLog.CtxWarnf(ctx, "[Outbox] sweep %s failed: %v", table, err)
			break
		}
		total += n
		if n < logSweepBatch {
			break
		}
	}
	if total > 0 {
		outboxLog.CtxInfof(ctx, "[Outbox] swept %d %s rows older than %dd", total, table, days)
	}
}
