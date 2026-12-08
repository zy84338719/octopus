package octopus_channel

import (
	"context"
	"strconv"

	"github.com/zy84338719/octopus/internal/middleware"
	channelsvc "github.com/zy84338719/octopus/internal/service/channel"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// WeixinClawQRCode 获取微信 ClawBot 绑定二维码（URL 内容，前端渲染为二维码图片）
// @router /api/v2/channel/weixin_claw/:id/qrcode [GET]
func WeixinClawQRCode(ctx context.Context, c *app.RequestContext) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		mw.ErrorResp(c, 400, "invalid channel id")
		return
	}
	svc_ := channelsvc.NewChannelService()
	view, err := svc_.WeixinClawQRCode(ctx, uint(id), middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, view)
}

// WeixinClawQRCodePNG 绑定二维码 PNG 图片（img 标签直接展示）
// @router /api/v2/channel/weixin_claw/:id/qrcode.png [GET]
func WeixinClawQRCodePNG(ctx context.Context, c *app.RequestContext) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		mw.ErrorResp(c, 400, "invalid channel id")
		return
	}
	svc_ := channelsvc.NewChannelService()
	png, err := svc_.WeixinClawQRCodePNG(ctx, uint(id), middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	c.Header("Content-Type", "image/png")
	c.Data(200, "image/png", png)
}

// WeixinClawBindStatus 轮询扫码状态；confirmed 时自动持久化 bot_token
// @router /api/v2/channel/weixin_claw/:id/bind/status [GET]
func WeixinClawBindStatus(ctx context.Context, c *app.RequestContext) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		mw.ErrorResp(c, 400, "invalid channel id")
		return
	}
	qrcode := c.Query("qrcode")
	if qrcode == "" {
		mw.ErrorResp(c, 400, "qrcode is required")
		return
	}
	svc_ := channelsvc.NewChannelService()
	status, err := svc_.WeixinClawBindStatus(ctx, uint(id), qrcode, middleware.GetUserId(c), middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, map[string]interface{}{"status": status})
}
