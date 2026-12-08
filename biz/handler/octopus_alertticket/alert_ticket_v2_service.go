package octopus_alertticket

import (
	"context"

	ticketmodel "github.com/zy84338719/octopus/biz/model/octopus_alert_ticket"
	"github.com/zy84338719/octopus/internal/middleware"
	"github.com/zy84338719/octopus/internal/models"
	ticketsvc "github.com/zy84338719/octopus/internal/service/alertticket"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// AlertTicketList 告警工单列表（firing/resolved 过滤 + 分页）
// @router /api/v2/alert/ticket/list [GET]
func AlertTicketList(ctx context.Context, c *app.RequestContext) {
	var req ticketmodel.AlertTicketListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	svc := ticketsvc.NewService()
	items, total, err := svc.List(ctx, req.GetStatus(), req.GetSource(), int(req.GetPage()), int(req.GetPageSize()),
		middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	out := make([]*ticketmodel.AlertTicketItem, 0, len(items))
	for _, t := range items {
		out = append(out, toItem(t))
	}
	middleware.OkData(c, &ticketmodel.AlertTicketListResp{
		List:  out,
		Total: ptrx.Of(total),
	})
}

// AlertTicketResolve 手动关单（误报终结，升级链随之停止）
// @router /api/v2/alert/ticket/resolve [POST]
func AlertTicketResolve(ctx context.Context, c *app.RequestContext) {
	var req ticketmodel.AlertTicketResolveReq
	if !middleware.Bind(c, &req) {
		return
	}

	svc := ticketsvc.NewService()
	if err := svc.Resolve(ctx, uint(req.GetID()), req.GetReason(), middleware.GetUserId(c), middleware.GetRole(c)); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &ticketmodel.AlertTicketResolveResp{Success: ptrx.Of(true)})
}

func toItem(t *models.AlertTicket) *ticketmodel.AlertTicketItem {
	item := &ticketmodel.AlertTicketItem{
		ID:              ptrx.Of(int64(t.ID)),
		Fingerprint:     ptrx.Of(t.Fingerprint),
		Source:          ptrx.Of(t.Source),
		Status:          ptrx.Of(t.Status),
		Severity:        ptrx.Of(t.Severity),
		Title:           ptrx.Of(t.Title),
		SuppressedCount: ptrx.Of(int32(t.SuppressedCount)),
		EscalatedCount:  ptrx.Of(int32(t.EscalatedCount)),
		FirstSeenAt:     ptrx.Of(t.FirstSeenAt.UnixMilli()),
		LastNotifiedAt:  ptrx.Of(t.LastNotifiedAt.UnixMilli()),
	}
	if t.ResolvedAt != nil {
		item.ResolvedAt = ptrx.Of(t.ResolvedAt.UnixMilli())
	}
	return item
}
