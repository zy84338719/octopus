package octopus_send

import (
	"context"

	sendmodel "github.com/zy84338719/octopus/biz/model/octopus_send"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/middleware"
	sendsvc "github.com/zy84338719/octopus/internal/service/send"
	"github.com/zy84338719/octopus/pkg"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// Send 统一发送 API
// @router /api/v2/send [POST]
func Send(ctx context.Context, c *app.RequestContext) {
	var req sendmodel.SendReq
	if !middleware.Bind(c, &req) {
		return
	}

	if len(req.ChannelIds) == 0 {
		mw.Fail(ctx, c, pkg.NewBadRequest("channelIds is required"))
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	sendReq := &engine.SendRequest{
		TemplateId: uint(req.GetTemplateId()),
		ChannelIds: make([]uint, 0, len(req.ChannelIds)),
		Variables:  req.Variables,
		MsgType:    req.GetMsgType(),
		// Idempotency-Key 头可选：重试场景防重复投递（已投递通道直接回放上次结果）
		IdempotencyKey: string(c.GetHeader("Idempotency-Key")),
		Uid:            uid,
		Role:           role,
	}
	for _, id := range req.ChannelIds {
		sendReq.ChannelIds = append(sendReq.ChannelIds, uint(id))
	}

	resp, err := sendsvc.NewSendService().Send(ctx, sendReq)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	sendResp := &sendmodel.SendResp{
		Total:   ptrx.Of(int32(resp.Total)),
		Success: ptrx.Of(int32(resp.Success)),
		Failed:  ptrx.Of(int32(resp.Failed)),
	}
	results := make([]*sendmodel.SendChannelResult, 0, len(resp.Results))
	for _, r := range resp.Results {
		results = append(results, &sendmodel.SendChannelResult{
			ChannelId:   ptrx.Of(int64(r.ChannelId)),
			ChannelName: ptrx.Of(r.ChannelName),
			Status:      ptrx.Of(r.Status),
			Error:       ptrx.Of(r.Error),
			Duration:    ptrx.Of(int64(r.Duration)),
			StatusCode:  ptrx.Of(int32(r.StatusCode)),
		})
	}
	sendResp.Results = results

	middleware.OkData(c, sendResp)
}

// SendQuick 快速发送（免模板）
// @router /api/v2/send/quick [POST]
func SendQuick(ctx context.Context, c *app.RequestContext) {
	var req sendmodel.SendQuickReq
	if !middleware.Bind(c, &req) {
		return
	}

	if req.Content == "" {
		mw.Fail(ctx, c, pkg.NewBadRequest("content is required"))
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	result, err := sendsvc.NewSendService().SendQuick(ctx, uint(req.ChannelId), req.Content, req.GetMsgType(), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkData(c, &sendmodel.SendQuickResp{
		Status:     ptrx.Of(result.Status),
		Error:      ptrx.Of(result.Error),
		Duration:   ptrx.Of(int64(result.Duration)),
		StatusCode: ptrx.Of(int32(result.StatusCode)),
	})
}
