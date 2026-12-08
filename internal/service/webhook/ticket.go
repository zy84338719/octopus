package webhook

// 告警工单落库：dedup 窗口与升级链共用工单（去重记录 LastNotifiedAt/SuppressedCount，
// 升级记录升级配置与最近实发内容）。

import (
	"context"
	"time"

	"github.com/oekit/gormx"
	"github.com/oekit/gormx/datatypes"

	"github.com/zy84338719/octopus/internal/models"
)

// upsertAlertTicket 建立或刷新 firing 工单（去重/升级共用一张表）。
//
// 并发兜底：fingerprint 有唯一索引（idx_alertticket_fp），多节点同时接入同指纹
// 告警时双方都可能通过前置 Find 判空——Create 撞唯一索引不视为错误，回表重查后
// 走 Update（口径与 outbox 幂等 enqueue 一致，gormx.IsUniqueViolation 三方言收编）。
func (s *WebhookService) upsertAlertTicket(ctx context.Context, ch *models.Channel, res *ingestParseResult,
	rule *models.RoutingRule, content string, now time.Time) error {

	repo := s.repo
	fp := res.defaultFp
	ticket, err := repo.AlertTicket.FindByFingerprint(ctx, ch.ID, fp)
	if err != nil {
		return err
	}
	if ticket == nil {
		ticket = &models.AlertTicket{
			IngestChannelId: ch.ID,
			Fingerprint:     fp,
			FirstSeenAt:     now,
		}
		applyAlertTicketFields(ticket, ch, res, rule, content, now)
		err = repo.AlertTicket.Create(ctx, ticket)
		if err == nil || !gormx.IsUniqueViolation(err) {
			return err
		}
		// 撞唯一索引：并发方先建单——回表重查改走更新
		ticket, err = repo.AlertTicket.FindByFingerprint(ctx, ch.ID, fp)
		if err != nil || ticket == nil {
			return err
		}
	}
	applyAlertTicketFields(ticket, ch, res, rule, content, now)
	return repo.AlertTicket.Update(ctx, ticket)
}

// applyAlertTicketFields 把本次事件快照刷进工单（新建与撞键重查更新共用一套字段）
func applyAlertTicketFields(ticket *models.AlertTicket, ch *models.Channel, res *ingestParseResult,
	rule *models.RoutingRule, content string, now time.Time) {

	ticket.Source = res.source
	ticket.Status = models.AlertTicketStatusFiring
	ticket.Severity = res.ruleCtx.Severity
	ticket.Title = res.vars["title"]
	ticket.LastMessage = content
	ticket.LastNotifiedAt = now
	ticket.ResolvedAt = nil
	ticket.SuppressedCount = 0
	if rule.Escalate != nil {
		ticket.EscalateChannelIds = datatypes.JSONSlice[uint](rule.Escalate.Channels)
		ticket.EscalateAfterMin = rule.Escalate.AfterMinutes
		ticket.EscalateMax = rule.Escalate.MaxRepeats
		if ticket.EscalateMax <= 0 {
			ticket.EscalateMax = 3
		}
	}
	ticket.EscalatedCount = 0
	ticket.LastEscalatedAt = nil
	ticket.Uid = ch.Uid
	ticket.TeamId = ch.TeamId
}
