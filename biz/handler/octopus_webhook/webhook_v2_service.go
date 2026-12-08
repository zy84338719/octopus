package octopus_webhook

import (
	"context"

	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/middleware"
	webhooksvc "github.com/zy84338719/octopus/internal/service/webhook"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/oekit/pkg/convert"
)

// WebhookAlertChannel 通过告警接入通道接收推送（prometheus/zeus/agent 通道类型）。
// token 定位通道，按通道类型解析 payload 后投递到目标通道。
// 默认异步（outbox）：渲染后立即返回，发送/重试/降级由后台 worker 负责；
// Idempotency-Key 头可选传入，防上游重试造成重复投递。
// @router /api/v2/webhook/alert/:token [POST]
func WebhookAlertChannel(ctx context.Context, c *app.RequestContext) {
	token := c.Param("token")
	if token == "" {
		mw.ErrorResp(c, 400, "token is required")
		return
	}

	body := c.Request.Body()
	if len(body) == 0 {
		mw.ErrorResp(c, 400, "empty body")
		return
	}

	var templateId uint64
	if s := c.Query("template_id"); s != "" {
		templateId = convert.Str2Uint64(s, 0)
	}

	// 配置经原子快照读取（Nacos 热更无锁生效）；未初始化时默认异步
	asyncIngest := true
	if cfg := infra.GetConfig(); cfg != nil {
		asyncIngest = cfg.Dispatch.GetAsyncIngest()
	}

	svc_ := webhooksvc.NewWebhookService()
	ok, message, sentCount, err := svc_.SendToAlertChannel(ctx, &webhooksvc.AlertChannelRequest{
		RawBody:        body,
		Token:          token,
		TemplateId:     uint(templateId),
		Async:          asyncIngest,
		IdempotencyKey: string(c.GetHeader("Idempotency-Key")),
		Uid:            middleware.GetUserId(c),
	})
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	if !ok {
		mw.ErrorResp(c, 400, message)
		return
	}

	sentCount32 := int32(sentCount)
	success := true
	middleware.OkData(c, map[string]interface{}{
		"success":   &success,
		"message":   &message,
		"sentCount": &sentCount32,
	})
}
