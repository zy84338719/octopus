package channel

// 通道类型登记表：类型名 → 展示名、描述、前端动态表单配置 Schema。
// 纯数据声明，与通道 CRUD 逻辑分离。

import (
	"github.com/oekit/pkg/ptrx"
	channelmodel "github.com/yi-nology/octopus/biz/model/octopus_channel"
)

var ValidChannelTypes = map[string]string{
	"webhook":       "Webhook 机器人",
	"email":         "邮件",
	"sms":           "短信",
	"wechat_mp":     "微信公众号",
	"wechat_app":    "企业微信应用",
	"dingtalk_work": "钉钉工作通知",
	"prometheus":    "Prometheus 告警接入",
	"zeus":          "Zeus 任务告警接入",
	"agent":         "智能体通知接入",
	"feishu_app":    "飞书应用机器人",
	"weixin_claw":   "微信 ClawBot",
	"dingtalk_bot":  "钉钉群机器人",
	"wecom_bot":     "企业微信机器人",
	"openclaw":      "OpenClaw 助理网关",
	"slack":         "Slack",
	"telegram":      "Telegram Bot",
	"discord":       "Discord",
	"feishu_bot":    "飞书群机器人",
	"onebot":        "OneBot v11（QQ）",
	"qq_official":   "QQ 官方机器人",
	"line":          "LINE",
	"kook":          "KOOK",
	"matrix":        "Matrix",
	"mattermost":    "Mattermost",
	"satori":        "Satori",
}

// isIngestChannelType 入向接入通道：仅接收推送、不能主动发送，也不能作为投递目标
func isIngestChannelType(t string) bool {
	return t == "prometheus" || t == "zeus" || t == "agent"
}

func (s *ChannelService) Types() []*channelmodel.ChannelTypeInfo {
	types := make([]*channelmodel.ChannelTypeInfo, 0, len(ValidChannelTypes))
	for t, name := range ValidChannelTypes {
		types = append(types, &channelmodel.ChannelTypeInfo{
			Type:         ptrx.Of(t),
			Name:         ptrx.Of(name),
			Description:  ptrx.Of(getTypeDescription(t)),
			ConfigSchema: ptrx.Of(getTypeConfigSchema(t)),
		})
	}
	return types
}

func getTypeDescription(t string) string {
	descs := map[string]string{
		"webhook":       "通过 Webhook URL 推送消息（支持企微、飞书、钉钉、蓝信等）",
		"email":         "通过 SMTP 协议发送邮件通知",
		"sms":           "通过短信网关发送短信通知（阿里云/腾讯云）",
		"wechat_mp":     "通过微信公众号模板消息推送通知",
		"wechat_app":    "通过企业微信应用消息推送通知",
		"dingtalk_work": "通过钉钉工作通知推送消息",
		"feishu_app":    "飞书自建应用交互机器人：应用身份发文本/富文本/交互卡片到群或个人",
		"weixin_claw":   "微信 ClawBot（iLink 个人号）：扫码绑定后双向收发文本消息",
		"dingtalk_bot":  "钉钉群机器人：access_token+可选加签，支持 text/link/markdown/actionCard/feedCard",
		"wecom_bot":     "企业微信机器人：Webhook 主动触达 + 智能机器人 WS 长连接双向收发（收消息自动回复、IM 指令确认）",
		"openclaw":      "OpenClaw AI 助理网关：通知交给 OpenClaw agent 处理并投递到微信/飞书等渠道",
		"prometheus":    "接收 Prometheus Alertmanager / Grafana 告警推送，解析后转发到目标通道",
		"zeus":          "接收 Zeus 定时任务平台的任务失败告警推送，解析后转发到目标通道",
		"agent":         "接收智能体平台（zcode/codex/cc 等）任务完成、权限确认等通知，按策略转发到目标通道",
		"slack":         "Slack 通道：支持 Incoming Webhook（只需 URL）和 Bot API（需 OAuth Token，支持富文本/Block Kit）",
		"telegram":      "Telegram Bot：支持双向收发（长轮询接收 + sendMessage 发送），可配置自动回复模板",
		"discord":       "Discord 通道：支持 Webhook（只需 URL）和 Bot Application（需 Token，支持 Embed 富文本）",
		"feishu_bot":    "飞书自定义机器人（群 Webhook）：发送 text/post/interactive 消息到飞书群，支持签名校验",
		"onebot":        "OneBot v11 HTTP API：通过 NapCat/Lagrange 等协议端发送 QQ 群/私聊消息",
		"qq_official":   "QQ 官方机器人：频道/群/单聊文本消息（app_id + client_secret）",
		"line":          "LINE Messaging API：Push Message 文本消息",
		"kook":          "KOOK 机器人：频道/私聊文本或 KMarkdown",
		"matrix":        "Matrix：向指定 Room 发送 m.text 消息",
		"mattermost":    "Mattermost：通过 REST API 向指定频道发送消息",
		"satori":        "Satori 协议：通过 message.create 发送消息（可对接 OneBot 等实现）",
	}
	if d, ok := descs[t]; ok {
		return d
	}
	return ""
}

func getTypeConfigSchema(t string) string {
	schemas := map[string]string{
		"webhook": `{"fields":[
			{"key":"webhook_url","label":"Webhook 地址","type":"string","required":true},
			{"key":"bot_type_id","label":"机器人类型","type":"select","required":true},
			{"key":"sign_secret","label":"签名密钥","type":"string","required":false},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","markdown"],"default":"text"},
			{"key":"http_method","label":"请求方法","type":"select","options":["POST","GET"],"default":"POST"},
			{"key":"custom_headers","label":"自定义请求头","type":"json","required":false},
			{"key":"token","label":"Bearer Token","type":"string","required":false},
			{"key":"keywords","label":"关键词列表","type":"array","required":false},
			{"key":"body_template","label":"自定义 Body 模板","type":"textarea","required":false}
		]}`,
		"email": `{"fields":[
			{"key":"smtp_host","label":"SMTP 服务器","type":"string","required":true},
			{"key":"smtp_port","label":"端口","type":"number","required":true,"default":465},
			{"key":"username","label":"用户名","type":"string","required":true},
			{"key":"password","label":"密码","type":"password","required":true},
			{"key":"from","label":"发件人","type":"string","required":true},
			{"key":"use_tls","label":"使用 TLS","type":"boolean","default":true}
		]}`,
		"sms": `{"fields":[
			{"key":"provider","label":"服务商","type":"select","options":["aliyun","tencent"],"required":true},
			{"key":"access_key","label":"AccessKey","type":"password","required":true},
			{"key":"access_secret","label":"AccessSecret","type":"password","required":true},
			{"key":"sign_name","label":"短信签名","type":"string","required":true},
			{"key":"template_code","label":"模板代码","type":"string","required":true},
			{"key":"phone_numbers","label":"默认接收号码","type":"string","required":false}
		]}`,
		"wechat_mp": `{"fields":[
			{"key":"app_id","label":"AppID","type":"string","required":true},
			{"key":"app_secret","label":"AppSecret","type":"password","required":true},
			{"key":"template_id","label":"模板消息 ID","type":"string","required":true},
			{"key":"to_user","label":"默认接收者 OpenID","type":"string","required":false},
			{"key":"url","label":"跳转链接","type":"string","required":false}
		]}`,
		"wechat_app": `{"fields":[
			{"key":"corp_id","label":"CorpID","type":"string","required":true},
			{"key":"agent_id","label":"AgentID","type":"number","required":true},
			{"key":"secret","label":"Secret","type":"password","required":true},
			{"key":"to_user","label":"默认接收人","type":"string","default":"@all"}
		]}`,
		"dingtalk_work": `{"fields":[
			{"key":"app_key","label":"AppKey","type":"string","required":true},
			{"key":"app_secret_dt","label":"AppSecret","type":"password","required":true},
			{"key":"agent_id_dt","label":"AgentID","type":"string","required":true},
			{"key":"dept_id","label":"部门 ID","type":"string","required":false}
		]}`,
		"prometheus": `{"fields":[
			{"key":"token","label":"接入 Token","type":"string","required":true,"placeholder":"留空自动生成"},
			{"key":"target_channel_ids","label":"目标投递通道","type":"channels","required":true},
			{"key":"msg_template_id","label":"自定义消息模板","type":"templates","required":false},
			{"key":"severity_filter","label":"级别过滤","type":"multiselect","options":["critical","warning","info","default"],"required":false},
			{"key":"ignore_resolved","label":"忽略恢复通知","type":"boolean","default":false}
		]}`,
		"zeus": `{"fields":[
			{"key":"token","label":"接入 Token","type":"string","required":true,"placeholder":"留空自动生成"},
			{"key":"target_channel_ids","label":"目标投递通道","type":"channels","required":true},
			{"key":"msg_template_id","label":"自定义消息模板","type":"templates","required":false}
		]}`,
		"agent": `{"fields":[
			{"key":"token","label":"接入 Token","type":"string","required":true,"placeholder":"留空自动生成"},
			{"key":"target_channel_ids","label":"目标投递通道","type":"channels","required":true},
			{"key":"msg_template_id","label":"自定义消息模板","type":"templates","required":false,"placeholder":"变量：agent/event/eventText/title/message/projectName/branch/sessionId"}
		]}`,
		"feishu_app": `{"fields":[
			{"key":"app_id","label":"App ID","type":"string","required":true},
			{"key":"app_secret","label":"App Secret","type":"password","required":true},
			{"key":"receive_id","label":"接收目标 ID","type":"string","required":true,"placeholder":"群 chat_id 或 open_id"},
			{"key":"receive_id_type","label":"目标类型","type":"select","options":["chat_id","open_id","user_id"],"default":"chat_id","required":false},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","interactive"],"default":"text","required":false},
			{"key":"reply_template_id","label":"自动回复模板","type":"templates","required":false,"placeholder":"收到文本消息时自动回复（可选）"}
		]}`,
		"wecom_bot": `{"fields":[
			{"key":"webhook_url","label":"机器人 Webhook 地址","type":"string","required":true,"placeholder":"主动触达走 Webhook 推送"},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["markdown","text"],"default":"markdown","required":false},
			{"key":"bot_id","label":"Bot ID（WS 接收用，可选）","type":"string","required":false,"placeholder":"配置后启用 WS 长连接接收消息"},
			{"key":"bot_secret","label":"Bot Secret（WS 接收用，可选）","type":"password","required":false},
			{"key":"reply_template_id","label":"自动回复模板","type":"templates","required":false,"placeholder":"收到文本消息时自动回复（可选）"}
		]}`,
		"dingtalk_bot": `{"fields":[
			{"key":"access_token","label":"Access Token","type":"password","required":true},
			{"key":"sign_secret","label":"加签密钥","type":"password","required":false,"placeholder":"加签模式的密钥（可选）"},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","link","markdown","actionCard","feedCard"],"default":"text","required":false}
		]}`,
		"weixin_claw": `{"fields":[
			{"key":"to_user_id","label":"触达目标联系人 ID","type":"string","required":true,"placeholder":"对方给机器人发过消息后获得"},
			{"key":"reply_template_id","label":"自动回复模板","type":"templates","required":false},
			{"key":"bot_token","label":"Bot Token","type":"password","required":false,"placeholder":"保存后通过扫码接口绑定"}
		]}`,
		"openclaw": `{"fields":[
			{"key":"hook_token","label":"Hook Token","type":"password","required":true},
			{"key":"gateway_url","label":"网关地址","type":"string","required":false,"placeholder":"默认 http://127.0.0.1:18789"},
			{"key":"agent_key","label":"Agent 标识","type":"string","required":false,"placeholder":"默认 main"},
			{"key":"session_key","label":"会话 Key","type":"string","required":false,"placeholder":"可选，固定会话"}
		]}`,
		"slack": `{"fields":[
			{"key":"webhook_url","label":"Incoming Webhook URL","type":"string","required":false,"placeholder":"与 Bot Token 二选一"},
			{"key":"bot_token","label":"Bot OAuth Token","type":"password","required":false,"placeholder":"xoxb- 开头，与 Webhook URL 二选一"},
			{"key":"channel","label":"目标频道","type":"string","required":false,"placeholder":"Bot 模式必填，频道 ID 或 #频道名"},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","mrkdwn","blocks"],"default":"text","required":false}
		]}`,
		"telegram": `{"fields":[
			{"key":"bot_token","label":"Bot Token","type":"password","required":true,"placeholder":"从 @BotFather 获取"},
			{"key":"chat_id","label":"聊天 ID","type":"string","required":true,"placeholder":"目标群组/频道/用户 ID（群组为负数）"},
			{"key":"parse_mode","label":"解析模式","type":"select","options":["HTML","MarkdownV2"],"default":"HTML","required":false},
			{"key":"reply_template_id","label":"自动回复模板","type":"templates","required":false,"placeholder":"收到消息时自动回复（可选）"},
			{"key":"receive_enabled","label":"启用接收","type":"boolean","default":false,"required":false}
		]}`,
		"discord": `{"fields":[
			{"key":"webhook_url","label":"Webhook URL","type":"string","required":false,"placeholder":"与 Bot Token 二选一"},
			{"key":"bot_token","label":"Bot Token","type":"password","required":false,"placeholder":"与 Webhook URL 二选一"},
			{"key":"channel_id","label":"频道 ID","type":"string","required":false,"placeholder":"Bot 模式必填"},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","embed"],"default":"text","required":false}
		]}`,
		"feishu_bot": `{"fields":[
			{"key":"webhook_url","label":"Webhook 地址","type":"string","required":true,"placeholder":"飞书群自定义机器人 Webhook 地址"},
			{"key":"sign_secret","label":"签名密钥","type":"password","required":false,"placeholder":"加签模式的密钥（可选）"},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","post","interactive"],"default":"text","required":false}
		]}`,
		"onebot": `{"fields":[
			{"key":"api_base","label":"OneBot HTTP API 地址","type":"string","required":true,"placeholder":"如 http://127.0.0.1:3000"},
			{"key":"access_token","label":"Access Token","type":"password","required":false},
			{"key":"target_type","label":"目标类型","type":"select","options":["group","private"],"default":"group","required":true},
			{"key":"target_id","label":"目标 ID","type":"string","required":true,"placeholder":"群号或 QQ 号"}
		]}`,
		"qq_official": `{"fields":[
			{"key":"app_id","label":"App ID","type":"string","required":true},
			{"key":"app_secret","label":"App Secret","type":"password","required":true},
			{"key":"target_type","label":"目标类型","type":"select","options":["channel","group","c2c"],"default":"channel","required":true},
			{"key":"target_id","label":"目标 ID","type":"string","required":true,"placeholder":"频道 ID / 群 OpenID / 用户 OpenID"},
			{"key":"msg_id","label":"被动回复 msg_id","type":"string","required":false,"placeholder":"可选，回复指定消息时使用"}
		]}`,
		"line": `{"fields":[
			{"key":"channel_access_token","label":"Channel Access Token","type":"password","required":true},
			{"key":"target_id","label":"目标 ID","type":"string","required":true,"placeholder":"用户/群/房间 ID"}
		]}`,
		"kook": `{"fields":[
			{"key":"token","label":"Bot Token","type":"password","required":true},
			{"key":"target_type","label":"目标类型","type":"select","options":["group","person"],"default":"group","required":true},
			{"key":"channel_id","label":"频道/用户 ID","type":"string","required":true},
			{"key":"msg_type","label":"默认消息类型","type":"select","options":["text","kmarkdown"],"default":"text","required":false}
		]}`,
		"matrix": `{"fields":[
			{"key":"homeserver_url","label":"Homeserver 地址","type":"string","required":true,"placeholder":"如 https://matrix.org"},
			{"key":"access_token","label":"Access Token","type":"password","required":true},
			{"key":"room_id","label":"Room ID","type":"string","required":true,"placeholder":"如 !abc:matrix.org"}
		]}`,
		"satori": `{"fields":[
			{"key":"api_base","label":"Satori API 地址","type":"string","required":true,"placeholder":"如 http://127.0.0.1:5600/v1"},
			{"key":"token","label":"Token","type":"password","required":true},
			{"key":"channel_id","label":"Channel ID","type":"string","required":true}
		]}`,
		"mattermost": `{"fields":[
			{"key":"server_url","label":"Mattermost 服务地址","type":"string","required":true,"placeholder":"如 https://mattermost.example.com"},
			{"key":"access_token","label":"Access Token","type":"password","required":true},
			{"key":"channel_id","label":"频道 ID","type":"string","required":true}
		]}`,
	}
	if s, ok := schemas[t]; ok {
		return s
	}
	return "{}"
}
