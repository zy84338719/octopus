package webhook

// 路由管线：隐式默认规则（legacyPipeline，存量零迁移语义）与声明式规则管线（rulePipeline：
// 静默 → 变量增强 → 去重窗口 → 条件动作渲染 → 升级链建单），以及共享的模板渲染。

import (
	"context"
	"fmt"
	"time"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/pkg"
)

// legacyPipeline 隐式默认规则：severity 白名单 + ignore_resolved + 单模板渲染 + 静态目标通道。
// 与规则化之前的语义完全一致（存量通道零迁移）。
func (s *WebhookService) legacyPipeline(ctx context.Context, cfg *models.ChannelConfig, ownerUid string, req *AlertChannelRequest, res *ingestParseResult) ([]deliveryGroup, string, error) {
	if res.source == "prometheus" || res.source == "grafana" {
		if cfg.IgnoreResolved && res.ruleCtx.Status == "resolved" {
			return nil, "resolved notification ignored by channel config", nil
		}
		if !matchesSeverityList(cfg.SeverityFilter, res.ruleCtx.Severity) {
			return nil, fmt.Sprintf("severity %q filtered by channel config", res.ruleCtx.Severity), nil
		}
	}
	content, err := s.renderIngest(ctx, ownerUid, req.TemplateId, cfg.MsgTemplateId, res.defaultTmpl, res.vars)
	if err != nil {
		return nil, "template render failed", err
	}
	return []deliveryGroup{{ChannelIds: cfg.TargetChannelIds, Content: content, TemplateId: req.TemplateId}}, "", nil
}

// rulePipeline 声明式规则管线：静默 → 变量增强 → 去重窗口 → 条件动作渲染 → 升级链建单
func (s *WebhookService) rulePipeline(ctx context.Context, ch *models.Channel, cfg *models.ChannelConfig,
	req *AlertChannelRequest, res *ingestParseResult, rule *models.RoutingRule) ([]deliveryGroup, string, error) {

	now := time.Now()
	repo := s.repo

	// 静默
	if IsSilenced(rule, res.ruleCtx, now) {
		return nil, "notification silenced by routing rule", nil
	}

	// 变量增强（渲染前生效，动作条件同样可见）
	vars := res.vars
	ApplyEnrich(rule, vars)
	res.ruleCtx.Vars = vars

	// 去重窗口（firing 才参与；resolved 载荷直接放行）
	var priorSuppressed int
	if rule.Dedup != nil && rule.Dedup.WindowSeconds > 0 && res.ruleCtx.Status != "resolved" {
		fp := DedupFingerprint(rule.Dedup.GroupBy, vars, res.defaultFp)
		ticket, err := repo.AlertTicket.FindByFingerprint(ctx, ch.ID, fp)
		if err != nil {
			return nil, "dedup check failed", err
		}
		if ticket != nil && ticket.Status == models.AlertTicketStatusFiring {
			window := time.Duration(rule.Dedup.WindowSeconds) * time.Second
			if now.Sub(ticket.LastNotifiedAt) < window {
				// 原子自增（SQL 表达式）：多节点并发 ingest 同指纹时读-改-写会互覆盖
				if err := repo.AlertTicket.IncrementSuppressed(ctx, ticket.ID); err != nil {
					log.CtxWarnf(ctx, "[AlertChannel] increment suppressed count failed: %v", err)
				}
				return nil, fmt.Sprintf("suppressed by dedup window (suppressed=%d)", ticket.SuppressedCount+1), nil
			}
			priorSuppressed = ticket.SuppressedCount
		}
		res.defaultFp = fp
	}
	// 抑制计数透出为模板变量（放行时告知期间压了多少条）
	if priorSuppressed > 0 {
		vars["suppressedCount"] = fmt.Sprintf("%d", priorSuppressed)
	}

	// 条件动作渲染（模板优先级：query > 动作模板 > 通道配置模板 > 内置默认）
	groups := make([]deliveryGroup, 0, len(rule.Actions))
	for i := range rule.Actions {
		action := &rule.Actions[i]
		if !ActionApplicable(action, vars) {
			continue
		}
		tmplId := req.TemplateId
		if tmplId == 0 {
			tmplId = action.TemplateId
		}
		content, err := s.renderIngest(ctx, ch.Uid, tmplId, cfg.MsgTemplateId, res.defaultTmpl, vars)
		if err != nil {
			return nil, "template render failed", err
		}
		// 订阅人偏好解析（P3①）：subscribers → 各自偏好通道，与直连通道合并去重
		channels := ResolveSubscribers(ctx, repo, action.Subscribers, action.Channels, res.source, res.ruleCtx.Priority, now)
		if len(channels) == 0 {
			continue
		}
		groups = append(groups, deliveryGroup{ChannelIds: channels, Content: content, TemplateId: tmplId})
	}
	if len(groups) == 0 {
		return nil, "no routing action matched", nil
	}

	// 工单落库：dedup 窗口与升级链共用工单（去重记录 LastNotifiedAt/SuppressedCount，
	// 升级记录升级配置与最近实发内容；纯去重工单无升级通道，escalator 会自动跳过）
	if rule.Escalate != nil || rule.Dedup != nil {
		if res.ruleCtx.Status != "resolved" {
			if err := s.upsertAlertTicket(ctx, ch, res, rule, groups[0].Content, now); err != nil {
				log.CtxWarnf(ctx, "[AlertChannel] upsert alert ticket failed: %v", err)
			}
		}
	}

	return groups, "", nil
}

// renderIngest 渲染：query 指定模板 > 通道配置模板 > 内置默认模板。
// 模板读按接入通道归属人 scope（内置模板可读）：query 的 template_id 是调用方
// 输入，不校验就能用他人模板渲染后投到本通道。
func (s *WebhookService) renderIngest(ctx context.Context, ownerUid string, templateId, channelTemplateId uint, defaultTmpl string, vars map[string]string) (string, error) {
	repo := s.repo
	if templateId == 0 {
		templateId = channelTemplateId
	}
	if templateId > 0 {
		tmpl, err := repo.MsgTemplate.FindByIdAndScopeOrBuiltin(ctx, templateId, ownerUid, "")
		if err != nil || tmpl == nil {
			// template_id 可来自 query 覆盖（调用方输入），也可能是通道配置指到了已删模板
			return "", pkg.NewNotFound(fmt.Sprintf("template not found: id=%d", templateId))
		}
		content, err := s.renderer.Render(tmpl.TemplateContent, vars)
		if err != nil {
			return "", pkg.NewBadRequest("template render failed: " + err.Error())
		}
		return content, nil
	}
	return s.renderer.Render(defaultTmpl, vars)
}

// matchesSeverityList 与原 MatchesSeverity 语义一致：逗号分隔白名单，空 = 放行
func matchesSeverityList(filter, severity string) bool {
	if filter == "" {
		return true
	}
	msg := &AlertMessage{Severity: severity}
	return msg.MatchesSeverity(filter)
}
