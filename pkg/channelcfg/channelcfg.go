// Package channelcfg 通道配置契约（库化边界）：所有通道适配器消费的配置结构。
// 从 models.ChannelConfig 平移而来；models.ChannelConfig 是本包的类型别名，
// octopus 侧调用点零改动。本包零内部依赖（仅 crypto），可随适配器整体抽为独立 module。
package channelcfg

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ChannelConfig 通道配置的通用结构，不同 Type 使用不同字段。
// 敏感字段按类型登记于 GetSensitiveFields（加密存储 + 回显掩码 + 回传合并掩码三点对称）。
type ChannelConfig struct {
	// webhook 类型
	WebhookUrl    string `json:"webhook_url,omitempty"`
	BotTypeId     uint   `json:"bot_type_id,omitempty"`
	SignSecret    string `json:"sign_secret,omitempty"`
	CustomHeaders string `json:"custom_headers,omitempty"`
	HttpMethod    string `json:"http_method,omitempty"`
	Token         string `json:"token,omitempty"`
	Keywords      string `json:"keywords,omitempty"`
	BodyTemplate  string `json:"body_template,omitempty"`
	MsgType       string `json:"msg_type,omitempty"`

	// email 类型
	SmtpHost string `json:"smtp_host,omitempty"`
	SmtpPort int    `json:"smtp_port,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	From     string `json:"from,omitempty"`
	UseTLS   bool   `json:"use_tls,omitempty"`

	// sms 类型
	Provider     string `json:"provider,omitempty"` // aliyun, tencent
	AccessKey    string `json:"access_key,omitempty"`
	AccessSecret string `json:"access_secret,omitempty"`
	SignName     string `json:"sign_name,omitempty"`
	TemplateCode string `json:"template_code,omitempty"`
	PhoneNumbers string `json:"phone_numbers,omitempty"` // 默认接收号码

	// wechat_mp 类型
	AppId      string `json:"app_id,omitempty"`
	AppSecret  string `json:"app_secret,omitempty"`
	TemplateId string `json:"template_id,omitempty"`
	Url        string `json:"url,omitempty"`
	ToUser     string `json:"to_user,omitempty"` // 默认接收者 openid

	// wechat_app 类型
	CorpId  string `json:"corp_id,omitempty"`
	AgentId int    `json:"agent_id,omitempty"`
	Secret  string `json:"secret,omitempty"`

	// dingtalk_work 类型
	AppKey      string `json:"app_key,omitempty"`
	AppSecretDT string `json:"app_secret_dt,omitempty"`
	AgentIdDT   string `json:"agent_id_dt,omitempty"`
	DeptId      string `json:"dept_id,omitempty"` // 部门 ID，可选

	// feishu_app 类型（飞书自建应用交互机器人）
	ReceiveId     string `json:"receive_id,omitempty"`
	ReceiveIdType string `json:"receive_id_type,omitempty"` // chat_id / open_id / user_id，默认 chat_id

	// dingtalk_bot 类型（钉钉群机器人：access_token + 可选加签，加签密钥复用 SignSecret）
	AccessToken string `json:"access_token,omitempty"` // 机器人 webhook 的 access_token（加密存储）

	// wecom_bot 类型（企业微信智能机器人，WS 长连接双向）
	BotID     string `json:"bot_id,omitempty"`
	BotSecret string `json:"bot_secret,omitempty"` // 加密存储

	// weixin_claw 类型（微信 ClawBot/iLink 个人号交互机器人）
	BotToken        string `json:"bot_token,omitempty"`         // 扫码确认后的 bot_token（加密存储）
	ToUserID        string `json:"to_user_id,omitempty"`        // 触达目标联系人/群
	ReplyTemplateID uint   `json:"reply_template_id,omitempty"` // 入站消息自动回复模板

	// openclaw 类型（OpenClaw AI 助理网关）
	GatewayUrl string `json:"gateway_url,omitempty"` // 默认 http://127.0.0.1:18789
	HookToken  string `json:"hook_token,omitempty"`
	AgentKey   string `json:"agent_key,omitempty"`
	SessionKey string `json:"session_key,omitempty"`

	// slack 类型（Slack Incoming Webhook / Bot API）
	// BotToken 复用上方 bot_token 字段；WebhookUrl 复用上方 webhook_url 字段
	Channel string `json:"channel,omitempty"` // Bot 模式目标频道 ID 或名称

	// telegram 类型（Telegram Bot）
	// BotToken 复用上方 bot_token 字段
	ChatId         string `json:"chat_id,omitempty"`         // 目标聊天 ID（群组/频道/用户）
	ParseMode      string `json:"parse_mode,omitempty"`      // HTML / MarkdownV2
	ReceiveEnabled bool   `json:"receive_enabled,omitempty"` // 启用长轮询接收

	// discord 类型（Discord Webhook / Bot）
	// BotToken 复用上方 bot_token 字段；WebhookUrl 复用上方 webhook_url 字段
	ChannelId string `json:"channel_id,omitempty"` // Bot 模式目标频道 ID

	// feishu_bot 类型（飞书自定义机器人 Webhook）
	// WebhookUrl 复用上方 webhook_url 字段；SignSecret 复用上方 sign_secret 字段；MsgType 复用上方 msg_type 字段

	// onebot / qq_official / line / kook / matrix / satori 等接入方式共用字段
	ApiBase            string `json:"api_base,omitempty"`             // OneBot / Satori HTTP API 根地址
	TargetType         string `json:"target_type,omitempty"`          // onebot: group/private; qq_official: channel/group/c2c; kook: group/person
	TargetId           string `json:"target_id,omitempty"`            // 目标群/用户/频道 ID（onebot/qq_official/line）
	HomeserverUrl      string `json:"homeserver_url,omitempty"`       // Matrix homeserver
	ServerUrl          string `json:"server_url,omitempty"`           // Mattermost server URL
	RoomId             string `json:"room_id,omitempty"`              // Matrix room ID
	ChannelAccessToken string `json:"channel_access_token,omitempty"` // LINE Messaging API channel access token
	MsgId              string `json:"msg_id,omitempty"`               // QQ 官方被动回复的 msg_id（可选）

	// prometheus / zeus / agent 类型（接入通道：接收 Alertmanager/Grafana、zeus 任务或智能体平台推送并转发到目标通道）
	// Token 复用上方 token 字段作为接入凭证 — 该类型下 token 为 URL 路径凭证，明文存储，不参与加密
	TargetChannelIds []uint `json:"target_channel_ids,omitempty"` // 告警实际投递的通道 ID 列表
	MsgTemplateId    uint   `json:"msg_template_id,omitempty"`    // 自定义消息模板（区别于 wechat_mp 的 template_id）
	SeverityFilter   string `json:"severity_filter,omitempty"`    // 逗号分隔的级别白名单，如 "critical,warning"
	IgnoreResolved   bool   `json:"ignore_resolved,omitempty"`    // 不发送恢复(resolved)通知
	// RoutingRules 声明式路由规则（P1）：按序取第一条命中规则，未命中或未配置回退上方默认行为
	RoutingRules []RoutingRule `json:"routing_rules,omitempty"`

	// agent 类型升级提醒（P2）：waiting_permission/input_required 会话无响应时重发
	EscalateAfterMin int    `json:"escalate_after_min,omitempty"` // 无响应多少分钟后提醒（0 = 不提醒）
	EscalateChannels []uint `json:"escalate_channels,omitempty"`  // 提醒投递通道（空 = 原目标通道）
	EscalateMax      int    `json:"escalate_max,omitempty"`       // 最多提醒次数（默认 3）

	// 通用可靠性配置（所有通道类型可用）
	FallbackChannelIds []uint `json:"fallback_channel_ids,omitempty"` // 主通道重试耗尽仍失败时的降级通道（只降级一层）
	RateLimitPerMin    int    `json:"rate_limit_per_min,omitempty"`   // 通道级限流（条/分钟），0 = 按通道类型默认值
}

// RoutingRule 声明式路由规则（P1，参考 Keep 的 match→actions 语义）。
// v1 存储在入向接入通道（prometheus/zeus/agent 类型）的 config.routing_rules 中，
// 按声明顺序取第一条命中的规则；无命中或未配置规则时回退通道配置的默认扇出行为。
type RoutingRule struct {
	Name    string        `json:"name,omitempty"`
	Match   RuleMatch     `json:"match,omitempty"`
	Actions []RuleAction  `json:"actions"`
	Dedup   *RuleDedup    `json:"dedup,omitempty"`
	Silence []RuleSilence `json:"silence,omitempty"`
	// Enrich 变量增强：变量名 → {标签值: 映射值}，如 {"env": {"cn-north": "北京机房"}}
	Enrich   map[string]map[string]string `json:"enrich,omitempty"`
	Escalate *RuleEscalate                `json:"escalate,omitempty"`
}

// RuleMatch 入向匹配条件（全部字段可选，空 = 恒匹配；非空字段之间为 AND）
type RuleMatch struct {
	Source   string            `json:"source,omitempty"`   // prometheus / grafana / zeus / agent
	Severity []string          `json:"severity,omitempty"` // 告警级别白名单
	Status   string            `json:"status,omitempty"`   // firing / resolved
	Labels   map[string]string `json:"labels,omitempty"`   // 标签子集匹配（值精确相等）
	Agent    string            `json:"agent,omitempty"`    // agent 平台标识
	Event    string            `json:"event,omitempty"`    // agent 事件
	Priority string            `json:"priority,omitempty"` // info / normal / urgent
	// Expr 通用条件表达式（对模板变量求值），如 `env == "prod"`
	Expr string `json:"expr,omitempty"`
}

// RuleAction 路由动作：把消息投递到一组通道（可用独立模板渲染）
type RuleAction struct {
	// If 动作级条件表达式，如 `severity == "critical"`；不满足则跳过该动作
	If string `json:"if,omitempty"`
	// Channels 直接指定的目标通道
	Channels []uint `json:"channels,omitempty"`
	// Subscribers 订阅人（zeus iam userId）：投递时按其偏好（订阅来源/免打扰窗口/启用态）
	// 解析为各自选择的通道集合，与 Channels 合并去重。urgent 通知无视免打扰窗口。
	Subscribers []string `json:"subscribers,omitempty"`
	TemplateId  uint     `json:"template_id,omitempty"` // 覆盖渲染模板（优先级高于通道配置模板）
}

// RuleDedup 聚合去重：窗口内同指纹只发一次（计数合并，下次放行以 suppressedCount 变量透出）
type RuleDedup struct {
	// GroupBy 参与指纹计算的变量名列表，如 ["alertname","instance"]；空 = 整体指纹
	GroupBy       []string `json:"group_by,omitempty"`
	WindowSeconds int      `json:"window_seconds"`
}

// RuleSilence 静默：命中的通知直接丢弃（Until 为空表示永久）
type RuleSilence struct {
	Match map[string]string `json:"match,omitempty"` // 标签子集匹配
	Expr  string            `json:"expr,omitempty"`  // 条件表达式（与 Match 任一命中即静默）
	Until string            `json:"until,omitempty"` // RFC3339，过期后不再静默
}

// RuleEscalate 升级链：工单在 AfterMinutes 后仍未恢复（resolved 事件关单）时，
// 向 Channels 重发最近一次通知，最多 MaxRepeats 次（默认 3）
type RuleEscalate struct {
	AfterMinutes int    `json:"after_minutes"`
	Channels     []uint `json:"channels"`
	MaxRepeats   int    `json:"max_repeats,omitempty"`
}

// GetSensitiveFields 返回需要加密的字段指针列表
func (c *ChannelConfig) GetSensitiveFields(channelType string) []*string {
	switch channelType {
	case "webhook":
		return []*string{&c.SignSecret, &c.Token}
	case "email":
		return []*string{&c.Password}
	case "sms":
		return []*string{&c.AccessKey, &c.AccessSecret}
	case "wechat_mp":
		return []*string{&c.AppSecret}
	case "wechat_app":
		return []*string{&c.Secret}
	case "dingtalk_work":
		return []*string{&c.AppSecretDT}
	case "feishu_app":
		return []*string{&c.AppSecret}
	case "openclaw":
		return []*string{&c.HookToken}
	case "wecom_bot":
		return []*string{&c.BotSecret}
	case "dingtalk_bot":
		return []*string{&c.AccessToken, &c.SignSecret}
	case "weixin_claw":
		return []*string{&c.BotToken}
	case "slack":
		return []*string{&c.BotToken}
	case "telegram":
		return []*string{&c.BotToken}
	case "discord":
		return []*string{&c.BotToken}
	case "feishu_bot":
		return []*string{&c.SignSecret}
	case "onebot":
		return []*string{&c.AccessToken}
	case "qq_official":
		return []*string{&c.AppSecret}
	case "line":
		return []*string{&c.ChannelAccessToken}
	case "kook":
		return []*string{&c.Token}
	case "matrix":
		return []*string{&c.AccessToken}
	case "mattermost":
		return []*string{&c.AccessToken}
	case "satori":
		return []*string{&c.Token}
	default:
		return nil
	}
}

// MergeMasked 将掩码字段替换为已有值
func (c *ChannelConfig) MergeMasked(existing *ChannelConfig, channelType string) {
	incoming := c.GetSensitiveFields(channelType)
	saved := existing.GetSensitiveFields(channelType)
	for i, f := range incoming {
		if f != nil && strings.Contains(*f, "****") && i < len(saved) && saved[i] != nil {
			*f = *saved[i]
		}
	}
}

// Parse 从 JSON 反序列化通道配置
func Parse(cfgJSON string) (*ChannelConfig, error) {
	var cfg ChannelConfig
	if cfgJSON == "" {
		return &cfg, nil
	}
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
		return nil, fmt.Errorf("invalid channel config: %w", err)
	}
	return &cfg, nil
}
