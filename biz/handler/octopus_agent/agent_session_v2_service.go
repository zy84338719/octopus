package octopus_agent

import (
	"context"

	agentmodel "github.com/zy84338719/octopus/biz/model/octopus_agent_session"
	"github.com/zy84338719/octopus/internal/middleware"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/service/agentsession"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// AgentSessionList 会话列表（agent/state/priority 过滤 + 分页）
// @router /api/v2/agent/session/list [GET]
func AgentSessionList(ctx context.Context, c *app.RequestContext) {
	var req agentmodel.AgentSessionListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	items, total, err := agentsession.NewService().List(ctx,
		req.GetAgent(), req.GetState(), req.GetPriority(), int(req.GetPage()), int(req.GetPageSize()),
		middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	out := make([]*agentmodel.AgentSessionItem, 0, len(items))
	for _, s := range items {
		out = append(out, toItem(s))
	}
	middleware.OkData(c, &agentmodel.AgentSessionListResp{
		List:  out,
		Total: ptrx.Of(total),
	})
}

func toItem(s *models.AgentSession) *agentmodel.AgentSessionItem {
	return &agentmodel.AgentSessionItem{
		ID:             ptrx.Of(int64(s.ID)),
		SessionId:      ptrx.Of(s.SessionId),
		Agent:          ptrx.Of(s.Agent),
		ProjectName:    ptrx.Of(s.ProjectName),
		Branch:         ptrx.Of(s.Branch),
		State:          ptrx.Of(s.State),
		Priority:       ptrx.Of(s.Priority),
		LastEvent:      ptrx.Of(s.LastEvent),
		LastMessage:    ptrx.Of(s.LastMessage),
		ReminderWorthy: ptrx.Of(s.ReminderWorthy),
		AckedBy:        ptrx.Of(s.AckedBy),
		EscalatedCount: ptrx.Of(int32(s.EscalatedCount)),
		LastEventAt:    ptrx.Of(s.LastEventAt.UnixMilli()),
	}
}

// AgentSessionConfirm 网页端会话确认（与 IM 指令 ok/deny/done 同一状态机；
// 非 admin 只能确认归属自己的会话）
// @router /api/v2/agent/session/confirm [POST]
func AgentSessionConfirm(ctx context.Context, c *app.RequestContext) {
	var req agentmodel.AgentSessionConfirmReq
	if !middleware.Bind(c, &req) {
		return
	}

	svc := agentsession.NewService()
	message, err := svc.Confirm(ctx, uint(req.GetID()), req.GetAction(), req.GetReason(),
		middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkData(c, &agentmodel.AgentSessionConfirmResp{
		Success: ptrx.Of(true),
		Message: ptrx.Of(message),
	})
}
