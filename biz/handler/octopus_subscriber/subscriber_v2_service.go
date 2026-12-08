package octopus_subscriber

import (
	"context"

	submodel "github.com/zy84338719/octopus/biz/model/octopus_subscriber"
	"github.com/zy84338719/octopus/internal/middleware"
	subsvc "github.com/zy84338719/octopus/internal/service/subscriber"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// SubscriberList 订阅偏好列表（非 admin 只见自己的）
// @router /api/v2/subscriber/list [GET]
func SubscriberList(ctx context.Context, c *app.RequestContext) {
	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := subsvc.NewSubscriberService()
	items, total, err := svc_.List(ctx, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	middleware.OkData(c, &submodel.SubscriberListResp{
		List:  items,
		Total: ptrx.Of(total),
	})
}

// SubscriberCreate 创建订阅偏好
// @router /api/v2/subscriber/create [POST]
func SubscriberCreate(ctx context.Context, c *app.RequestContext) {
	var req submodel.SubscriberCreateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := subsvc.NewSubscriberService()
	if err := svc_.Create(ctx, &req, uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &submodel.SubscriberActionResp{Success: ptrx.Of(true)})
}

// SubscriberUpdate 更新订阅偏好
// @router /api/v2/subscriber/update [POST]
func SubscriberUpdate(ctx context.Context, c *app.RequestContext) {
	var req submodel.SubscriberUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := subsvc.NewSubscriberService()
	if err := svc_.Update(ctx, &req, uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &submodel.SubscriberActionResp{Success: ptrx.Of(true)})
}

// SubscriberDelete 删除订阅偏好
// @router /api/v2/subscriber/delete [POST]
func SubscriberDelete(ctx context.Context, c *app.RequestContext) {
	var req submodel.SubscriberDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc_ := subsvc.NewSubscriberService()
	if err := svc_.Delete(ctx, uint(req.ID), uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &submodel.SubscriberActionResp{Success: ptrx.Of(true)})
}
