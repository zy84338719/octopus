package octopus_msg_template

import (
	"context"

	msgtplmodel "github.com/zy84338719/octopus/biz/model/octopus_msg_template"
	"github.com/zy84338719/octopus/internal/dto"
	"github.com/zy84338719/octopus/internal/middleware"
	msgtplsvc "github.com/zy84338719/octopus/internal/service/msgtemplate"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// MsgTemplateList .
// @router /api/v2/msg-template/list [GET]
func MsgTemplateList(ctx context.Context, c *app.RequestContext) {
	var req msgtplmodel.MsgTemplateListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := msgtplsvc.NewMsgTemplateService()
	templates, err := svc_.List(ctx, req.GetCategory(), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkList(c, dto.FromMsgTemplateList(templates), int64(len(templates)))
}

// MsgTemplateCreate .
// @router /api/v2/msg-template/create [POST]
func MsgTemplateCreate(ctx context.Context, c *app.RequestContext) {
	var req msgtplmodel.MsgTemplateCreateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)

	svc_ := msgtplsvc.NewMsgTemplateService()
	t, err := svc_.Create(ctx, &req, uid)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromMsgTemplate(t))
}

// MsgTemplateUpdate .
// @router /api/v2/msg-template/update [POST]
func MsgTemplateUpdate(ctx context.Context, c *app.RequestContext) {
	var req msgtplmodel.MsgTemplateUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := msgtplsvc.NewMsgTemplateService()
	_, err := svc_.Update(ctx, &req, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// MsgTemplateDelete .
// @router /api/v2/msg-template/delete [POST]
func MsgTemplateDelete(ctx context.Context, c *app.RequestContext) {
	var req msgtplmodel.MsgTemplateDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := msgtplsvc.NewMsgTemplateService()
	err := svc_.Delete(ctx, uint(req.ID), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}
