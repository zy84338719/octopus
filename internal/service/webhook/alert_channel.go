package webhook

// 接入入口：POST /api/v2/webhook/alert/{token} → 定位通道 → 解析 → 路由管线 → 投递。
// 分层文件：ingest.go（token 定位与 payload 解析）、pipeline.go（默认/规则管线与渲染）、
// ticket.go（告警工单落库）、deliver.go（同步/异步投递）。

import (
	"context"
	"time"

	"github.com/zy84338719/octopus/internal/models"
)

// AlertChannelRequest 告警接入通道请求
type AlertChannelRequest struct {
	RawBody    []byte // 原始 JSON body（Alertmanager / Grafana / zeus 任务格式，按通道类型解析）
	Token      string // URL 路径中的接入凭证
	TemplateId uint   // query 参数覆盖的消息模板 ID，优先级高于通道配置
	// Async 异步投递（outbox）：渲染后落 pending 立即返回，由 worker 负责发送/重试/降级
	Async bool
	// IdempotencyKey 调用方 Idempotency-Key 头，防上游重试造成重复投递
	IdempotencyKey string
	Uid            string
	TeamId         string
}

// SendToAlertChannel 处理接入通道的推送：定位通道 → 按类型解析 → 路由规则（或默认行为）→ 渲染 → 投递。
// 通道配置 routing_rules 非空时走声明式规则管线（P1：match/actions/dedup/silence/enrich/escalate），
// 否则保持默认行为（severity_filter / ignore_resolved / target_channel_ids 即隐式默认规则，存量零迁移）。
func (s *WebhookService) SendToAlertChannel(ctx context.Context, req *AlertChannelRequest) (bool, string, int, error) {
	repo := s.repo

	// 1. 按 token 定位接入通道（prometheus / zeus / agent）
	ch, cfg, err := findIngestChannelByToken(ctx, repo, req.Token)
	if err != nil {
		return false, "channel query failed", 0, err
	}
	if ch == nil {
		return false, "invalid token", 0, nil
	}

	// 2. 按通道类型解析 payload
	res, badMsg := s.parseIngest(ctx, ch, cfg, req.RawBody)
	if res == nil {
		return false, badMsg, 0, nil
	}

	// 3. 路由选择：通道配置 routing_rules 非空时取第一条命中规则，否则回退默认行为
	rules := cfg.RoutingRules
	var rule *models.RoutingRule
	if len(rules) > 0 {
		rule = FirstMatchingRule(rules, res.ruleCtx)
	}

	// 4. 恢复检测：resolved 载荷按指纹关单（无论是否配置规则，都不再升级重发）。
	// 指纹集合 = 载荷指纹 + 默认指纹 + 命中规则的去重指纹（工单指纹可能由 group_by 派生）
	if res.ruleCtx.Status == "resolved" {
		fps := append([]string{}, res.resolvedFps...)
		fps = append(fps, res.defaultFp)
		if rule != nil && rule.Dedup != nil {
			// 去重指纹口径与 firing 侧对齐：rulePipeline 在 enrich 后的变量上取指纹
			// （先 enrich 再 dedup），group_by 引用被映射键时原始变量算出的指纹
			// 对不上工单，恢复载荷将永远关不掉单、升级链无限重发
			enriched := make(map[string]string, len(res.vars))
			for k, v := range res.vars {
				enriched[k] = v
			}
			ApplyEnrich(rule, enriched)
			fps = append(fps, DedupFingerprint(rule.Dedup.GroupBy, enriched, res.defaultFp))
		}
		if n, err := repo.AlertTicket.ResolveByFingerprints(ctx, ch.ID, fps, time.Now()); err != nil {
			log.CtxWarnf(ctx, "[AlertChannel] resolve tickets failed: %v", err)
		} else if n > 0 {
			log.CtxInfof(ctx, "[AlertChannel] resolved %d alert ticket(s)", n)
		}
	}

	var groups []deliveryGroup
	if rule == nil {
		groups, badMsg, err = s.legacyPipeline(ctx, cfg, ch.Uid, req, res)
	} else {
		groups, badMsg, err = s.rulePipeline(ctx, ch, cfg, req, res, rule)
	}
	if err != nil {
		return false, badMsg, 0, err
	}
	if groups == nil {
		return true, badMsg, 0, nil // 被过滤/静默/去重抑制
	}

	// 5. agent 会话状态机（P2）：事件聚合 + 待确认提示行。
	// 会话 LastMessage 存不带提示行的基础内容；提示行在提醒重发时按会话现状再生成
	if res.agent != nil {
		// 会话的 TargetChannelIds 记录本次实际扇出的全部目标通道（含路由规则
		// actions/subscribers 解析结果），IM 指令确认据此校验来源机器人通道。
		targetIDs := make([]uint, 0, len(groups))
		seen := make(map[uint]struct{}, len(groups))
		for _, g := range groups {
			for _, id := range g.ChannelIds {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				targetIDs = append(targetIDs, id)
			}
		}
		sess := s.upsertAgentSession(ctx, ch, cfg, res.agent, res.agentMsg, groups[0].Content, targetIDs)
		if sess != nil && sess.ReminderWorthy {
			hint := agentAckHint(sess)
			for i := range groups {
				groups[i].Content += hint
			}
		}
	}

	// 6. 站内收件箱留痕（P3.3）：每事件一条，漏掉的 IM 消息站内可查，也是 digest 聚合数据源
	s.writeInboxItem(ctx, ch, res, groups)

	// 7. 投递：异步（默认）落 outbox 由 worker 发送/重试/降级；同步模式直接扇出
	sent, err := s.deliverGroups(ctx, req, ch, cfg, groups)
	if err != nil {
		return false, "send failed", 0, err
	}
	return true, "ok", sent, nil
}

// writeInboxItem 把一次通知写入通道归属人的收件箱（内容取第一条投递组，含确认提示行）。
// 仅实际投递的通知入箱；被静默/去重抑制的不写（收件箱是通知流，审计走 send_log/audit_logs）。
func (s *WebhookService) writeInboxItem(ctx context.Context, ch *models.Channel, res *ingestParseResult, groups []deliveryGroup) {
	if len(groups) == 0 {
		return
	}
	item := &models.InboxItem{
		Uid:               ch.Uid,
		TeamId:            ch.TeamId,
		Source:            res.source,
		Ref:               res.inboxRef,
		Title:             res.vars["title"],
		Content:           groups[0].Content,
		Priority:          res.ruleCtx.Priority,
		IngestChannelId:   ch.ID,
		IngestChannelName: ch.Name,
	}
	if item.Priority == "" {
		item.Priority = models.PriorityNormal
	}
	if err := s.repo.Inbox.Create(ctx, item); err != nil {
		log.CtxWarnf(ctx, "[AlertChannel] write inbox item failed: %v", err)
	}
}
