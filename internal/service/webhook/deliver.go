package webhook

// 投递层：把路由管线产出的投递组落到 outbox（异步）或 dispatcher（同步扇出）。

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
)

// deliveryGroup 一组同内容投递：规则动作产出的渲染结果 + 目标通道
type deliveryGroup struct {
	ChannelIds []uint
	Content    string
	TemplateId uint
}

// deliverGroups 投递全部组：异步走 outbox（按组入队），同步走 dispatcher（逐组扇出）。
// 返回实际受理/成功的通道数。
func (s *WebhookService) deliverGroups(ctx context.Context, req *AlertChannelRequest, ch *models.Channel,
	cfg *models.ChannelConfig, groups []deliveryGroup) (int, error) {

	sent := 0
	if req.Async {
		worker := engine.DefaultOutbox
		if worker == nil {
			return 0, fmt.Errorf("outbox worker not initialized")
		}
		for _, g := range groups {
			// duplicated=true 表示幂等键已全部覆盖、本轮无新入队（queued=0），响应计数如实反映
			queued, _, err := worker.Enqueue(ctx, g.ChannelIds, g.Content, "", g.TemplateId,
				ch.Uid, ch.TeamId, req.IdempotencyKey, 0)
			if err != nil {
				return sent, err
			}
			sent += queued
		}
		return sent, nil
	}

	// 同步扇出。接入请求来自 Alertmanager/Grafana/zeus，没有用户上下文；目标通道是通道配置里明确指定的，
	// 因此以通道所有者身份 + admin 角色派发，避免被请求方 scope 过滤掉
	dispatcher := engine.DefaultDispatcher
	if dispatcher == nil {
		return 0, fmt.Errorf("send dispatcher not initialized")
	}
	for _, g := range groups {
		resp, err := dispatcher.Dispatch(ctx, &engine.SendRequest{
			ChannelIds:     g.ChannelIds,
			Content:        g.Content,
			IdempotencyKey: req.IdempotencyKey,
			Uid:            ch.Uid,
			Role:           "admin",
		})
		if err != nil {
			return sent, err
		}
		sent += resp.Success
	}
	return sent, nil
}
