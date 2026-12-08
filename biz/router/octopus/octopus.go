package octopus

import (
	"github.com/cloudwego/hertz/pkg/app/server"

	octopus_agent "github.com/zy84338719/octopus/biz/handler/octopus_agent"
	octopus_alertticket "github.com/zy84338719/octopus/biz/handler/octopus_alertticket"
	octopus_apikey "github.com/zy84338719/octopus/biz/handler/octopus_apikey"
	octopus_channel "github.com/zy84338719/octopus/biz/handler/octopus_channel"
	octopus_content "github.com/zy84338719/octopus/biz/handler/octopus_content"
	octopus_ext "github.com/zy84338719/octopus/biz/handler/octopus_ext"
	octopus_inbox "github.com/zy84338719/octopus/biz/handler/octopus_inbox"
	octopus_msg_template "github.com/zy84338719/octopus/biz/handler/octopus_msg_template"
	octopus_platform "github.com/zy84338719/octopus/biz/handler/octopus_platform"
	octopus_send "github.com/zy84338719/octopus/biz/handler/octopus_send"
	octopus_send_log "github.com/zy84338719/octopus/biz/handler/octopus_send_log"
	octopus_subscriber "github.com/zy84338719/octopus/biz/handler/octopus_subscriber"
	octopus_task "github.com/zy84338719/octopus/biz/handler/octopus_task"
	octopus_webhook "github.com/zy84338719/octopus/biz/handler/octopus_webhook"
)

func Register(r *server.Hertz) {
	root := r.Group("/", rootMw()...)
	{
		_api := root.Group("/api", _apiMw()...)
		{
			_v2 := _api.Group("/v2", _v2Mw()...)

			// Send API
			_v2.POST("/send", append(_send0Mw(), octopus_send.Send)...)
			_send := _v2.Group("/send", _sendMw()...)
			_send.POST("/quick", append(_sendquickMw(), octopus_send.SendQuick)...)

			// Webhook API（告警接入：token 定位通道，按通道类型解析 payload）
			_webhook := _v2.Group("/webhook", _webhookMw()...)
			_webhook.POST("/alert/:token", append(_webhookalertMw(), octopus_webhook.WebhookAlertChannel)...)

			// Channel API
			_channel := _v2.Group("/channel", _channelMw()...)
			_channel.GET("/list", append(_channellistMw(), octopus_channel.ChannelList)...)
			_channel.POST("/create", append(_channelcreateMw(), octopus_channel.ChannelCreate)...)
			_channel.POST("/update", append(_channelupdateMw(), octopus_channel.ChannelUpdate)...)
			_channel.POST("/delete", append(_channeldeleteMw(), octopus_channel.ChannelDelete)...)
			_channel.POST("/test", append(_channeltestMw(), octopus_channel.ChannelTest)...)
			_channel.GET("/types", append(_channeltypesMw(), octopus_channel.ChannelTypes)...)
			_channel.GET("/weixin_claw/:id/qrcode", append(_channelweixinclawqrcodeMw(), octopus_channel.WeixinClawQRCode)...)
			_channel.GET("/weixin_claw/:id/qrcode.png", append(_channelweixinclawqrcodepngMw(), octopus_channel.WeixinClawQRCodePNG)...)
			_channel.GET("/weixin_claw/:id/bind/status", append(_channelweixinclawbindstatusMw(), octopus_channel.WeixinClawBindStatus)...)

			// Content API
			_content := _v2.Group("/content", _contentMw()...)
			_content.POST("/preview", append(_contentpreviewMw(), octopus_content.ContentPreview)...)
			_content.GET("/sources", append(_contentsourcesMw(), octopus_content.ContentSources)...)

			// MsgTemplate API
			_msg_template := _v2.Group("/msg-template", _msg_templateMw()...)
			_msg_template.GET("/list", append(_msgtemplatelistMw(), octopus_msg_template.MsgTemplateList)...)
			_msg_template.POST("/create", append(_msgtemplatecreateMw(), octopus_msg_template.MsgTemplateCreate)...)
			_msg_template.POST("/delete", append(_msgtemplatedeleteMw(), octopus_msg_template.MsgTemplateDelete)...)
			_msg_template.POST("/update", append(_msgtemplateupdateMw(), octopus_msg_template.MsgTemplateUpdate)...)

			// Platform API
			_platform := _v2.Group("/platform", _platformMw()...)
			_platform.POST("/create", append(_platformcreateMw(), octopus_platform.PlatformCreate)...)
			_platform.POST("/delete", append(_platformdeleteMw(), octopus_platform.PlatformDelete)...)
			_platform.GET("/detail", append(_platformdetailMw(), octopus_platform.PlatformDetail)...)
			_platform.GET("/list", append(_platformlistMw(), octopus_platform.PlatformList)...)
			_platform.POST("/preview", append(_platformpreviewMw(), octopus_platform.PlatformPreview)...)
			_platform.POST("/update", append(_platformupdateMw(), octopus_platform.PlatformUpdate)...)

			// SendLog API
			_sendlog := _v2.Group("/sendlog", _sendlogMw()...)
			_sendlog.GET("/list", append(_sendloglistMw(), octopus_send_log.SendLogList)...)
			_sendlog.GET("/stats", append(_sendlogstatsMw(), octopus_send_log.SendLogStats)...)

			// Inbox API（站内收件箱：入站通知的站内通知中心）
			_inbox := _v2.Group("/inbox", _inboxMw()...)
			_inbox.GET("/list", append(_inboxlistMw(), octopus_inbox.InboxList)...)
			_inbox.POST("/read", append(_inboxreadMw(), octopus_inbox.InboxRead)...)
			_inbox.GET("/unread_count", append(_inboxunreadcountMw(), octopus_inbox.InboxUnreadCount)...)

			// Subscriber API（订阅偏好：规则 actions.subscribers 消费）
			_subscriber := _v2.Group("/subscriber", _subscriberMw()...)
			_subscriber.GET("/list", append(_subscriberlistMw(), octopus_subscriber.SubscriberList)...)
			_subscriber.POST("/create", append(_subscribercreateMw(), octopus_subscriber.SubscriberCreate)...)
			_subscriber.POST("/update", append(_subscriberupdateMw(), octopus_subscriber.SubscriberUpdate)...)
			_subscriber.POST("/delete", append(_subscriberdeleteMw(), octopus_subscriber.SubscriberDelete)...)

			// Agent Session API（智能体会话查询）
			_agent := _v2.Group("/agent", _agentMw()...)
			_agent.GET("/session/list", append(_agentsessionlistMw(), octopus_agent.AgentSessionList)...)
			_agent.POST("/session/confirm", append(_agentsessionconfirmMw(), octopus_agent.AgentSessionConfirm)...)

			// AlertTicket API（告警工单运维：firing/resolved 可视化 + 手动关单）
			_alert := _v2.Group("/alert", _alertticketMw()...)
			_alert.GET("/ticket/list", append(_alertticketlistMw(), octopus_alertticket.AlertTicketList)...)
			_alert.POST("/ticket/resolve", append(_alertticketresolveMw(), octopus_alertticket.AlertTicketResolve)...)

			// ApiKey API（集成方密钥管理：创建响应一次性返回明文 key）
			_apikey := _v2.Group("/apikey", _apikeyMw()...)
			_apikey.GET("/list", append(_apikeylistMw(), octopus_apikey.ApiKeyList)...)
			_apikey.POST("/create", append(_apikeycreateMw(), octopus_apikey.ApiKeyCreate)...)
			_apikey.POST("/update", append(_apikeyupdateMw(), octopus_apikey.ApiKeyUpdate)...)
			_apikey.POST("/delete", append(_apikeydeleteMw(), octopus_apikey.ApiKeyDelete)...)

			// Ext API（集成方使用面：X-API-Key 凭证鉴权，KeyAuth 中间件，免网关 JWT）
			_ext := _v2.Group("/ext", _extMw()...)
			_extsend := _ext.Group("/send", _extsendMw()...)
			_extsend.POST("/quick", append(_extsendquickMw(), octopus_ext.ExtQuickSend)...)
			_extagent := _ext.Group("/agent", _extagentMw()...)
			_extagent.GET("/ack", append(_extagentackMw(), octopus_ext.ExtAgentAck)...)

			// Task API
			_task := _v2.Group("/task", _taskMw()...)
			_task.POST("/batch", append(_taskbatchMw(), octopus_task.TaskBatch)...)
			_task.POST("/create", append(_taskcreateMw(), octopus_task.TaskCreate)...)
			_task.POST("/delete", append(_taskdeleteMw(), octopus_task.TaskDelete)...)
			_task.GET("/detail", append(_taskdetailMw(), octopus_task.TaskDetail)...)
			_task.GET("/list", append(_tasklistMw(), octopus_task.TaskList)...)
			// zeus task 到点回调（token 凭证，免 JWT，见 catalog.SkipPrefixes）
			_task.POST("/trigger/:token", append(_tasktriggerMw(), octopus_task.TaskTrigger)...)
			_task.POST("/test", append(_tasktestMw(), octopus_task.TaskTest)...)
			_task.POST("/update", append(_taskupdateMw(), octopus_task.TaskUpdate)...)
		}
	}
}
