include "base.thrift"
include "octopus_task.thrift"
include "octopus_content.thrift"
include "octopus_platform.thrift"
include "octopus_send_log.thrift"
include "octopus_msg_template.thrift"
include "octopus_channel.thrift"
include "octopus_send.thrift"
include "octopus_webhook.thrift"
include "octopus_inbox.thrift"
include "octopus_subscriber.thrift"
include "octopus_agent_session.thrift"
include "octopus_apikey.thrift"
include "octopus_alert_ticket.thrift"

service TaskV2Service {
    octopus_task.TimerTaskItem TaskCreate(1: octopus_task.TaskCreateReq req) (api.post="/api/v2/task/create")
    base.Empty TaskUpdate(1: octopus_task.TaskUpdateReq req) (api.post="/api/v2/task/update")
    base.Empty TaskDelete(1: octopus_task.TaskDeleteReq req) (api.post="/api/v2/task/delete")
    octopus_task.TaskListResp TaskList(1: octopus_task.TaskListReq req) (api.get="/api/v2/task/list")
    octopus_task.TimerTaskItem TaskDetail(1: octopus_task.TaskDetailReq req) (api.get="/api/v2/task/detail")
    base.Empty TaskBatch(1: octopus_task.TaskBatchReq req) (api.post="/api/v2/task/batch")
    octopus_task.TaskTestResp TaskTest(1: octopus_task.TaskTestReq req) (api.post="/api/v2/task/test")
    // zeus task 到点回调触发一次发送（token 即任务凭证，免 JWT，见 catalog.SkipPrefixes）
    octopus_task.TaskTriggerResp TaskTrigger(1: octopus_task.TaskTriggerReq req) (api.post="/api/v2/task/trigger/:token")
}

service ContentV2Service {
    octopus_content.ContentSourcesResp ContentSources(1: octopus_content.ContentSourcesReq req) (api.get="/api/v2/content/sources")
    octopus_content.ContentPreviewResp ContentPreview(1: octopus_content.ContentPreviewReq req) (api.post="/api/v2/content/preview")
}

service PlatformV2Service {
    octopus_platform.PlatformItem PlatformCreate(1: octopus_platform.PlatformCreateReq req) (api.post="/api/v2/platform/create")
    octopus_platform.PlatformItem PlatformUpdate(1: octopus_platform.PlatformUpdateReq req) (api.post="/api/v2/platform/update")
    base.Empty PlatformDelete(1: octopus_platform.PlatformDeleteReq req) (api.post="/api/v2/platform/delete")
    octopus_platform.PlatformListResp PlatformList(1: octopus_platform.PlatformListReq req) (api.get="/api/v2/platform/list")
    octopus_platform.PlatformItem PlatformDetail(1: octopus_platform.PlatformDetailReq req) (api.get="/api/v2/platform/detail")
    octopus_platform.PlatformPreviewResp PlatformPreview(1: octopus_platform.PlatformPreviewReq req) (api.post="/api/v2/platform/preview")
}

service SendLogV2Service {
    octopus_send_log.SendLogListResp SendLogList(1: octopus_send_log.SendLogListReq req) (api.get="/api/v2/sendlog/list")
    octopus_send_log.SendLogStatsResp SendLogStats(1: octopus_send_log.SendLogStatsReq req) (api.get="/api/v2/sendlog/stats")
}

service MsgTemplateV2Service {
    octopus_msg_template.MsgTemplateListResp MsgTemplateList(1: octopus_msg_template.MsgTemplateListReq req) (api.get="/api/v2/msg-template/list")
    octopus_msg_template.MsgTemplateItem MsgTemplateCreate(1: octopus_msg_template.MsgTemplateCreateReq req) (api.post="/api/v2/msg-template/create")
    base.Empty MsgTemplateUpdate(1: octopus_msg_template.MsgTemplateUpdateReq req) (api.post="/api/v2/msg-template/update")
    base.Empty MsgTemplateDelete(1: octopus_msg_template.MsgTemplateDeleteReq req) (api.post="/api/v2/msg-template/delete")
}

service ChannelV2Service {
    octopus_channel.ChannelListResp ChannelList(1: octopus_channel.ChannelListReq req) (api.get="/api/v2/channel/list")
    octopus_channel.ChannelItem ChannelCreate(1: octopus_channel.ChannelCreateReq req) (api.post="/api/v2/channel/create")
    base.Empty ChannelUpdate(1: octopus_channel.ChannelUpdateReq req) (api.post="/api/v2/channel/update")
    base.Empty ChannelDelete(1: octopus_channel.ChannelDeleteReq req) (api.post="/api/v2/channel/delete")
    octopus_channel.ChannelTestResp ChannelTest(1: octopus_channel.ChannelTestReq req) (api.post="/api/v2/channel/test")
    octopus_channel.ChannelTypesResp ChannelTypes(1: base.Empty req) (api.get="/api/v2/channel/types")
    // 微信 ClawBot 扫码绑定（iLink 登录二维码 → 轮询确认 → 持久化 bot_token）
    octopus_channel.WeixinClawQRCodeResp WeixinClawQRCode(1: octopus_channel.WeixinClawQRCodeReq req) (api.get="/api/v2/channel/weixin_claw/:id/qrcode")
    octopus_channel.WeixinClawQRCodePNGResp WeixinClawQRCodePNG(1: octopus_channel.WeixinClawQRCodePNGReq req) (api.get="/api/v2/channel/weixin_claw/:id/qrcode.png")
    octopus_channel.WeixinClawBindStatusResp WeixinClawBindStatus(1: octopus_channel.WeixinClawBindStatusReq req) (api.get="/api/v2/channel/weixin_claw/:id/bind/status")
}

service SendV2Service {
    octopus_send.SendResp Send(1: octopus_send.SendReq req) (api.post="/api/v2/send")
    octopus_send.SendQuickResp SendQuick(1: octopus_send.SendQuickReq req) (api.post="/api/v2/send/quick")
}

// 注意：webhook 接口 handler 为手写（需透传 Alertmanager/Grafana 原始 body），
// 不依赖 hz 生成代码，biz/model/octopus_webhook 无需生成。
// 注意：webhook 接口 handler 为手写（需透传 Alertmanager/Grafana 原始 body），
// 不依赖 hz 生成代码。旧版直连入口 /webhook/prometheus|grafana 已随告警接入通道下线。
service WebhookV2Service {
    // 告警接入通道：token 为通道配置中的接入凭证（URL 路径参数），
    // 按通道类型解析 prometheus/grafana/zeus/agent payload 后扇出到目标通道
    octopus_webhook.WebhookAlertChannelResp WebhookAlertChannel(1: octopus_webhook.WebhookAlertChannelReq req) (api.post="/api/v2/webhook/alert/:token")
}

service InboxV2Service {
    octopus_inbox.InboxListResp InboxList(1: octopus_inbox.InboxListReq req) (api.get="/api/v2/inbox/list")
    octopus_inbox.InboxReadResp InboxRead(1: octopus_inbox.InboxReadReq req) (api.post="/api/v2/inbox/read")
    octopus_inbox.InboxUnreadCountResp InboxUnreadCount(1: octopus_inbox.InboxUnreadCountReq req) (api.get="/api/v2/inbox/unread_count")
}

service SubscriberV2Service {
    octopus_subscriber.SubscriberListResp SubscriberList(1: octopus_subscriber.SubscriberListReq req) (api.get="/api/v2/subscriber/list")
    octopus_subscriber.SubscriberActionResp SubscriberCreate(1: octopus_subscriber.SubscriberCreateReq req) (api.post="/api/v2/subscriber/create")
    octopus_subscriber.SubscriberActionResp SubscriberUpdate(1: octopus_subscriber.SubscriberUpdateReq req) (api.post="/api/v2/subscriber/update")
    octopus_subscriber.SubscriberActionResp SubscriberDelete(1: octopus_subscriber.SubscriberDeleteReq req) (api.post="/api/v2/subscriber/delete")
}

service ApiKeyV2Service {
    // 集成方 API Key 管理（创建响应一次性返回明文 key，库内只存哈希）
    octopus_apikey.ApiKeyListResp ApiKeyList(1: octopus_apikey.ApiKeyListReq req) (api.get="/api/v2/apikey/list")
    octopus_apikey.ApiKeyCreateResp ApiKeyCreate(1: octopus_apikey.ApiKeyCreateReq req) (api.post="/api/v2/apikey/create")
    octopus_apikey.ApiKeyActionResp ApiKeyUpdate(1: octopus_apikey.ApiKeyUpdateReq req) (api.post="/api/v2/apikey/update")
    octopus_apikey.ApiKeyActionResp ApiKeyDelete(1: octopus_apikey.ApiKeyDeleteReq req) (api.post="/api/v2/apikey/delete")
}

service ExtV2Service {
    // 集成方快速发送：X-API-Key 凭证鉴权（octopus KeyAuth 中间件），免网关 JWT
    octopus_send.SendQuickResp ExtQuickSend(1: octopus_apikey.ExtQuickSendReq req) (api.post="/api/v2/ext/send/quick")
    // agent 侧回传：agent hooks 脚本轮询会话确认结果（X-API-Key 凭证，scope = key 归属人）
    octopus_agent_session.AgentSessionAckResp ExtAgentAck(1: octopus_apikey.ExtAgentAckReq req) (api.get="/api/v2/ext/agent/ack")
}

service AgentSessionV2Service {
    octopus_agent_session.AgentSessionListResp AgentSessionList(1: octopus_agent_session.AgentSessionListReq req) (api.get="/api/v2/agent/session/list")
    // 网页端会话确认（与 IM 指令 ok/deny/done 同一状态机；POST 需权限码 octopus:agent:write）
    octopus_agent_session.AgentSessionConfirmResp AgentSessionConfirm(1: octopus_agent_session.AgentSessionConfirmReq req) (api.post="/api/v2/agent/session/confirm")
}

service AlertTicketV2Service {
    // 告警工单列表（firing/resolved 过滤 + 分页）
    octopus_alert_ticket.AlertTicketListResp AlertTicketList(1: octopus_alert_ticket.AlertTicketListReq req) (api.get="/api/v2/alert/ticket/list")
    // 手动关单（误报终结；POST 需权限码 octopus:alert:write）
    octopus_alert_ticket.AlertTicketResolveResp AlertTicketResolve(1: octopus_alert_ticket.AlertTicketResolveReq req) (api.post="/api/v2/alert/ticket/resolve")
}
