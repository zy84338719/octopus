package octopus_inbox

import (
	"context"

	inboxmodel "github.com/zy84338719/octopus/biz/model/octopus_inbox"
	"github.com/zy84338719/octopus/internal/middleware"
	inboxsvc "github.com/zy84338719/octopus/internal/service/inbox"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// InboxList 收件箱列表（分页，附未读数）
// @router /api/v2/inbox/list [GET]
func InboxList(ctx context.Context, c *app.RequestContext) {
	var req inboxmodel.InboxListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := inboxsvc.NewInboxService()
	items, total, unread, err := svc_.List(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	resp := &inboxmodel.InboxListResp{
		List:        items,
		Total:       ptrx.Of(total),
		UnreadCount: ptrx.Of(unread),
	}
	middleware.OkData(c, resp)
}

// InboxRead 标记已读（指定 ids 或全部）
// @router /api/v2/inbox/read [POST]
func InboxRead(ctx context.Context, c *app.RequestContext) {
	var req inboxmodel.InboxReadReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := inboxsvc.NewInboxService()
	marked, err := svc_.MarkRead(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkData(c, &inboxmodel.InboxReadResp{Marked: ptrx.Of(marked)})
}

// InboxUnreadCount 当前用户未读数
// @router /api/v2/inbox/unread_count [GET]
func InboxUnreadCount(ctx context.Context, c *app.RequestContext) {
	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := inboxsvc.NewInboxService()
	count, err := svc_.UnreadCount(ctx, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkData(c, &inboxmodel.InboxUnreadCountResp{Count: ptrx.Of(count)})
}
