package octopus_channel

import (
	"context"

	channelmodel "github.com/zy84338719/octopus/biz/model/octopus_channel"
	"github.com/zy84338719/octopus/internal/dto"
	"github.com/zy84338719/octopus/internal/middleware"
	channelsvc "github.com/zy84338719/octopus/internal/service/channel"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// ChannelList .
// @router /api/v2/channel/list [GET]
func ChannelList(ctx context.Context, c *app.RequestContext) {
	var req channelmodel.ChannelListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := channelsvc.NewChannelService()
	channels, total, err := svc_.List(ctx, req.GetType(), int(req.GetPage()), int(req.GetPageSize()), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkList(c, dto.FromChannelList(channels), total)
}

// ChannelCreate .
// @router /api/v2/channel/create [POST]
func ChannelCreate(ctx context.Context, c *app.RequestContext) {
	var req channelmodel.ChannelCreateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)

	svc_ := channelsvc.NewChannelService()
	ch, err := svc_.Create(ctx, &req, uid, middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromChannel(ch))
}

// ChannelUpdate .
// @router /api/v2/channel/update [POST]
func ChannelUpdate(ctx context.Context, c *app.RequestContext) {
	var req channelmodel.ChannelUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := channelsvc.NewChannelService()
	_, err := svc_.Update(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// ChannelDelete .
// @router /api/v2/channel/delete [POST]
func ChannelDelete(ctx context.Context, c *app.RequestContext) {
	var req channelmodel.ChannelDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := channelsvc.NewChannelService()
	err := svc_.Delete(ctx, uint(req.ID), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// ChannelTest .
// @router /api/v2/channel/test [POST]
func ChannelTest(ctx context.Context, c *app.RequestContext) {
	var req channelmodel.ChannelTestReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := channelsvc.NewChannelService()
	ok, message, err := svc_.Test(ctx, uint(req.ID), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &channelmodel.ChannelTestResp{Success: &ok, Message: &message})
}

// ChannelTypes .
// @router /api/v2/channel/types [GET]
func ChannelTypes(ctx context.Context, c *app.RequestContext) {
	svc_ := channelsvc.NewChannelService()
	types := svc_.Types()
	middleware.OkData(c, &channelmodel.ChannelTypesResp{Types: types})
}
