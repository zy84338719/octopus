package octopus_apikey

import (
	"context"

	apikeymodel "github.com/zy84338719/octopus/biz/model/octopus_apikey"
	"github.com/zy84338719/octopus/internal/middleware"
	apikeysvc "github.com/zy84338719/octopus/internal/service/apikey"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/ptrx"

	"github.com/cloudwego/hertz/pkg/app"
)

// ApiKeyList 集成方密钥列表（非 admin 只见自己的；只回前缀不回哈希/明文）
// @router /api/v2/apikey/list [GET]
func ApiKeyList(ctx context.Context, c *app.RequestContext) {
	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)

	svc := apikeysvc.NewApiKeyService()
	items, total, err := svc.List(ctx, uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &apikeymodel.ApiKeyListResp{
		List:  items,
		Total: ptrx.Of(total),
	})
}

// ApiKeyCreate 创建密钥。明文 key 仅本次响应返回一次（库内只存哈希），前端需提示立即保存
// @router /api/v2/apikey/create [POST]
func ApiKeyCreate(ctx context.Context, c *app.RequestContext) {
	var req apikeymodel.ApiKeyCreateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)

	svc := apikeysvc.NewApiKeyService()
	key, item, err := svc.Create(ctx, &req, uid, middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &apikeymodel.ApiKeyCreateResp{
		Success: ptrx.Of(true),
		Key:     ptrx.Of(key),
		Item:    item,
	})
}

// ApiKeyUpdate 更新名称/配额/启停（key 本身不可改）
// @router /api/v2/apikey/update [POST]
func ApiKeyUpdate(ctx context.Context, c *app.RequestContext) {
	var req apikeymodel.ApiKeyUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	svc := apikeysvc.NewApiKeyService()
	if err := svc.Update(ctx, &req, middleware.GetUserId(c), middleware.GetRole(c)); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &apikeymodel.ApiKeyActionResp{Success: ptrx.Of(true)})
}

// ApiKeyDelete 删除密钥（立即失效）
// @router /api/v2/apikey/delete [POST]
func ApiKeyDelete(ctx context.Context, c *app.RequestContext) {
	var req apikeymodel.ApiKeyDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	svc := apikeysvc.NewApiKeyService()
	if err := svc.Delete(ctx, uint(req.GetID()), middleware.GetUserId(c), middleware.GetRole(c)); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, &apikeymodel.ApiKeyActionResp{Success: ptrx.Of(true)})
}
