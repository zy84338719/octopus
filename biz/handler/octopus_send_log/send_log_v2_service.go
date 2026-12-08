package octopus_send_log

import (
	"context"

	mw "github.com/oekit/middleware"
	sendlogmodel "github.com/yi-nology/octopus/biz/model/octopus_send_log"
	"github.com/yi-nology/octopus/internal/middleware"
	sendlogsvc "github.com/yi-nology/octopus/internal/service/sendlog"

	"github.com/cloudwego/hertz/pkg/app"
)

// SendLogList .
// @router /api/v2/sendlog/list [GET]
func SendLogList(ctx context.Context, c *app.RequestContext) {
	var req sendlogmodel.SendLogListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := sendlogsvc.NewSendLogService()
	items, total, err := svc_.List(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkList(c, items, total)
}

// SendLogStats .
// @router /api/v2/sendlog/stats [GET]
func SendLogStats(ctx context.Context, c *app.RequestContext) {
	var req sendlogmodel.SendLogStatsReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := sendlogsvc.NewSendLogService()
	stats, total, err := svc_.Stats(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkList(c, stats, total)
}
