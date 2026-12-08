package engine

import (
	"context"
	"strconv"
	"time"

	"github.com/zy84338719/octopus/internal/models"
)

// escalationMaxBatch 单轮升级/提醒检查处理的工单与会话数量上限（防止故障风暴时 worker 被打满）
const escalationMaxBatch = 100

// checkEscalations 升级/提醒巡检（挂在 OutboxWorker.Tick 上，随投递节奏周期执行）：
// 1. firing 告警工单超过升级间隔仍未恢复 → 向升级通道重发最近通知（限次）；
// 2. 待确认 agent 会话超过提醒间隔仍无响应 → 向升级通道（或原目标通道）重发（限次）。
// 到期判断在内存中做（工单/会话量级小，避免 DB 方言相关的时间比较差异）。
func (w *OutboxWorker) checkEscalations(ctx context.Context) {
	if w.EscalateInterval > 0 {
		if !w.lastEscalateSync.IsZero() && time.Since(w.lastEscalateSync) < w.EscalateInterval {
			return
		}
		w.lastEscalateSync = time.Now()
	}
	w.escalateAlertTickets(ctx)
	w.remindAgentSessions(ctx)
}

// escalateAlertTickets firing 工单升级重发
func (w *OutboxWorker) escalateAlertTickets(ctx context.Context) {
	tickets, err := w.repo.AlertTicket.FindFiringWithEscalation(ctx)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Escalate] load firing tickets failed: %v", err)
		return
	}
	now := time.Now()
	for i, t := range tickets {
		if i >= escalationMaxBatch {
			break
		}
		if t.EscalateAfterMin <= 0 || t.EscalatedCount >= t.EscalateMax {
			continue
		}
		if now.Before(t.NextEscalateAt()) {
			continue
		}
		channels := t.EscalateChannelIds
		if len(channels) == 0 {
			continue
		}
		content := escalatePrefix("告警仍未恢复", t.EscalatedCount+1, t.Title) + t.LastMessage
		if _, _, err := w.Enqueue(ctx, channels, content, "", 0, t.Uid, t.TeamId, "", 0); err != nil {
			outboxLog.CtxWarnf(ctx, "[Escalate] ticket %d enqueue failed: %v", t.ID, err)
			continue
		}
		t.EscalatedCount++
		nowCopy := now
		t.LastEscalatedAt = &nowCopy
		if err := w.repo.AlertTicket.Update(ctx, t); err != nil {
			outboxLog.CtxWarnf(ctx, "[Escalate] ticket %d update failed: %v", t.ID, err)
		} else {
			outboxLog.CtxInfof(ctx, "[Escalate] ticket %d (%s) escalated x%d to %d channel(s)",
				t.ID, t.Fingerprint[:min(8, len(t.Fingerprint))], t.EscalatedCount, len(channels))
		}
	}
}

// remindAgentSessions 待确认 agent 会话提醒重发
func (w *OutboxWorker) remindAgentSessions(ctx context.Context) {
	sessions, err := w.repo.AgentSess.FindDueForReminder(ctx)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Escalate] load due sessions failed: %v", err)
		return
	}
	now := time.Now()
	for i, s := range sessions {
		if i >= escalationMaxBatch {
			break
		}
		if s.EscalateAfterMin <= 0 {
			continue
		}
		if now.Before(s.NextReminderAt()) {
			continue
		}
		channels := s.EscalateChannelIds
		if len(channels) == 0 {
			channels = s.TargetChannelIds
		}
		if len(channels) == 0 {
			continue
		}
		content := escalatePrefix(reminderText(s.State), s.EscalatedCount+1, s.ProjectNameOrAgent()) + s.LastMessage
		if s.ReminderWorthy {
			content += "\n\n✅ 回复「ok " + strconv.FormatUint(uint64(s.ID), 10) + "」确认 / ❌ 回复「deny " + strconv.FormatUint(uint64(s.ID), 10) + " 原因」拒绝"
		}
		if _, _, err := w.Enqueue(ctx, channels, content, "", 0, s.Uid, s.TeamId, "", 0); err != nil {
			outboxLog.CtxWarnf(ctx, "[Escalate] session %d enqueue failed: %v", s.ID, err)
			continue
		}
		s.EscalatedCount++
		nowCopy := now
		s.LastEscalatedAt = &nowCopy
		if err := w.repo.AgentSess.Update(ctx, s); err != nil {
			outboxLog.CtxWarnf(ctx, "[Escalate] session %d update failed: %v", s.ID, err)
		} else {
			outboxLog.CtxInfof(ctx, "[Escalate] session %d (%s) reminder x%d to %d channel(s)",
				s.ID, s.SessionId, s.EscalatedCount, len(channels))
		}
	}
}

func escalatePrefix(reason string, times int, subject string) string {
	prefix := "⏰ [升级提醒 x" + strconv.Itoa(times) + "]"
	if reason != "" {
		prefix += " " + reason
	}
	if subject != "" {
		prefix += "（" + subject + "）"
	}
	return prefix + "\n\n"
}

func reminderText(state string) string {
	if state == models.AgentSessionWaitingPermission {
		return "权限请求仍待确认"
	}
	return "输入请求仍待确认"
}
