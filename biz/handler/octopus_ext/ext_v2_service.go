package octopus_ext

import (
	"context"

	agentmodel "github.com/zy84338719/octopus/biz/model/octopus_agent_session"
	apikeymodel "github.com/zy84338719/octopus/biz/model/octopus_apikey"
	sendmodel "github.com/zy84338719/octopus/biz/model/octopus_send"
	"github.com/zy84338719/octopus/internal/middleware"
	agentsessionsvc "github.com/zy84338719/octopus/internal/service/agentsession"
	sendsvc "github.com/zy84338719/octopus/internal/service/send"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// ExtQuickSend 集成方快速发送（免模板）：X-API-Key 凭证鉴权（APIKeyAuth 中间件
// 已注入 key 归属人身份），数据可见范围即 key 归属人的通道 scope。
// @router /api/v2/ext/send/quick [POST]
func ExtQuickSend(ctx context.Context, c *app.RequestContext) {
	var req apikeymodel.ExtQuickSendReq
	if !middleware.Bind(c, &req) {
		return
	}
	if req.GetContent() == "" {
		mw.ErrorResp(c, 400, "content is required")
		return
	}

	// 身份来自 KeyAuth 注入的 X-Auth-User-ID（key 归属人），非 admin 权限
	uid := middleware.GetUserId(c)

	result, err := sendsvc.NewSendService().SendQuick(ctx, uint(req.GetChannelId()), req.GetContent(), req.GetMsgType(), uid, "")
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

// ExtAgentAck agent 侧回传（P2.4 后半）：agent hooks 脚本轮询本端点，
// 取回 IM/网页侧的会话确认结果（approve/deny/done）写回 agent 终端。
// X-API-Key 鉴权，scope 严格限制为 key 归属人的会话；未确认时 ack 为 null。
// @router /api/v2/ext/agent/ack [GET]
func ExtAgentAck(ctx context.Context, c *app.RequestContext) {
	var req apikeymodel.ExtAgentAckReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)

	res, err := agentsessionsvc.NewService().Ack(ctx, req.GetSessionId(), uid)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	resp := &agentmodel.AgentSessionAckResp{
		SessionId: ptrx.Of(res.SessionId),
		Agent:     ptrx.Of(res.Agent),
		State:     ptrx.Of(res.State),
	}
	if res.Ack != nil {
		resp.Ack = &agentmodel.AgentSessionAck{
			Action: ptrx.Of(res.Ack.Action),
			By:     ptrx.Of(res.Ack.By),
			Reason: ptrx.Of(res.Ack.Reason),
			At:     ptrx.Of(res.Ack.At),
		}
	}
	middleware.OkData(c, resp)
}
