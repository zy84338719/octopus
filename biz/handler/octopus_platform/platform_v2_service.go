package octopus_platform

import (
	"context"

	octopus_platform "github.com/zy84338719/octopus/biz/model/octopus_platform"
	"github.com/zy84338719/octopus/internal/dto"
	"github.com/zy84338719/octopus/internal/middleware"
	"github.com/zy84338719/octopus/internal/service/platform"
	"github.com/zy84338719/octopus/pkg"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// PlatformCreate .
// @router /api/v2/platform/create [POST]
func PlatformCreate(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformCreateReq
	if !middleware.Bind(c, &req) {
		return
	}
	if req.Name == "" {
		mw.Fail(ctx, c, pkg.NewBadRequest("name is required"))
		return
	}
	if req.PayloadTemplates == "" {
		mw.Fail(ctx, c, pkg.NewBadRequest("payload_templates is required"))
		return
	}

	uid := middleware.GetUserId(c)

	svc_ := platform.NewPlatformService()
	bt, err := svc_.Create(ctx, &req, uid)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromBotType(bt))
}

// PlatformUpdate .
// @router /api/v2/platform/update [POST]
func PlatformUpdate(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := platform.NewPlatformService()
	bt, err := svc_.Update(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromBotType(bt))
}

// PlatformDelete .
// @router /api/v2/platform/delete [POST]
func PlatformDelete(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := platform.NewPlatformService()
	err := svc_.Delete(ctx, uint(req.Type), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// PlatformList .
// @router /api/v2/platform/list [GET]
func PlatformList(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := platform.NewPlatformService()
	botTypes, err := svc_.List(ctx, req.GetSystemOnly(), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkList(c, dto.FromBotTypeList(botTypes), int64(len(botTypes)))
}

// PlatformDetail .
// @router /api/v2/platform/detail [GET]
func PlatformDetail(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformDetailReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	svc_ := platform.NewPlatformService()
	bt, err := svc_.Detail(ctx, uint(req.Type))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromBotType(bt))
}

// PlatformPreview .
// @router /api/v2/platform/preview [POST]
func PlatformPreview(ctx context.Context, c *app.RequestContext) {
	var req octopus_platform.PlatformPreviewReq
	if !middleware.Bind(c, &req) {
		return
	}

	svc_ := platform.NewPlatformService()
	rendered, err := svc_.Preview(ctx, uint(req.GetPlatformType()), req.GetPayloadTemplate(), req.Content, req.MsgType, req.GetExtra())
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &octopus_platform.PlatformPreviewResp{RenderedPayload: &rendered})
}
