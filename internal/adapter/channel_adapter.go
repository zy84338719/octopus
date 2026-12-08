package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/yi-nology/octopus/internal/infra"
	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// ChannelView 通道视图（库化边界）：适配器消费的最小通道契约。
// models.Channel 实现本接口（ParseConfig 签名一致），octopus 调用方零适配。
type ChannelView interface {
	ParseConfig() (*channelcfg.ChannelConfig, error)
}

// ChannelAdapter 通道适配器接口 — 所有通道类型必须实现
type ChannelAdapter interface {
	// Send 通过通道发送消息
	Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error)
	// ValidateConfig 校验通道配置是否合法
	ValidateConfig(config map[string]interface{}) error
	// Type 返回通道类型标识
	Type() string
}

// ConfigTester 可选接口：适配器实现它即支持通道"连接测试"。
// 每种类型的测试口径由各适配器自持（配置完整性校验 + 关键信息回显），
// 通道 service 的 Test 按类型断言委托，不再维护集中 switch。
type ConfigTester interface {
	TestConfig(cfg *channelcfg.ChannelConfig) (ok bool, message string)
}

// ChannelSendResult 通道发送结果
type ChannelSendResult struct {
	StatusCode   int    `json:"status_code"`
	ResponseBody string `json:"response_body"`
	Duration     int64  `json:"duration"` // 毫秒
	// RetryAfter 响应头 Retry-After 解析值（RFC 7231，仅 429/503 等限流场景有意义；
	// 0 = 未提供或不可解析）。engine 侧用作退避建议（retry.DelayHint 契约），
	// 同步/异步两条重试路径都不再拍脑袋定等待。
	RetryAfter time.Duration `json:"retry_after,omitempty"`
	Error      error         `json:"error"`
}

var (
	channelRegistry   = map[string]ChannelAdapter{}
	channelRegistryMu sync.RWMutex
)

func RegisterChannelAdapter(channelType string, adapter ChannelAdapter) {
	channelRegistryMu.Lock()
	defer channelRegistryMu.Unlock()
	channelRegistry[channelType] = adapter
}

func GetChannelAdapter(channelType string) (ChannelAdapter, bool) {
	channelRegistryMu.RLock()
	defer channelRegistryMu.RUnlock()
	a, ok := channelRegistry[channelType]
	return a, ok
}

// validateIngestChannelConfig 入向接入通道（prometheus/zeus）共用的配置校验：
// token 必填，至少一个目标投递通道
func validateIngestChannelConfig(config map[string]interface{}) error {
	token, _ := config["token"].(string)
	if token == "" {
		return errors.New("token is required")
	}
	targets, ok := config["target_channel_ids"].([]interface{})
	if !ok || len(targets) == 0 {
		return errors.New("target_channel_ids requires at least one channel")
	}
	for i, t := range targets {
		if id, ok := t.(float64); !ok || id <= 0 {
			return fmt.Errorf("target_channel_ids[%d] is not a valid channel id", i)
		}
	}
	return nil
}

// InitChannelAdapters 初始化所有内置通道适配器
func InitChannelAdapters() {
	RegisterChannelAdapter("webhook", NewWebhookChannelAdapter())
	RegisterChannelAdapter("email", NewEmailAdapter())
	RegisterChannelAdapter("wechat_app", NewWechatAppAdapter())
	RegisterChannelAdapter("dingtalk_work", NewDingtalkWorkAdapter())
	RegisterChannelAdapter("wechat_mp", NewWechatMpAdapter())
	RegisterChannelAdapter("prometheus", NewPrometheusChannelAdapter())
	RegisterChannelAdapter("zeus", NewZeusChannelAdapter())
	RegisterChannelAdapter("agent", NewAgentChannelAdapter())
	RegisterChannelAdapter("feishu_app", NewFeishuAppAdapter())
	RegisterChannelAdapter("wecom_bot", NewWecomBotAdapter())
	RegisterChannelAdapter("openclaw", NewOpenClawAdapter())
	RegisterChannelAdapter("weixin_claw", NewWeixinClawAdapter())
	RegisterChannelAdapter("dingtalk_bot", NewDingTalkBotAdapter())
	RegisterChannelAdapter("slack", NewSlackAdapter())
	RegisterChannelAdapter("telegram", NewTelegramAdapter())
	RegisterChannelAdapter("discord", NewDiscordAdapter())
	RegisterChannelAdapter("feishu_bot", NewFeishuBotAdapter())
	RegisterChannelAdapter("onebot", NewOneBotAdapter())
	RegisterChannelAdapter("qq_official", NewQQOfficialAdapter())
	RegisterChannelAdapter("line", NewLineAdapter())
	RegisterChannelAdapter("kook", NewKookAdapter())
	RegisterChannelAdapter("matrix", NewMatrixAdapter())
	RegisterChannelAdapter("mattermost", NewMattermostAdapter())
	RegisterChannelAdapter("satori", NewSatoriAdapter())
	// sms 适配器需要云 SDK 依赖，后续按需添加
}

// WebhookChannelAdapter 通道适配器：包装已有的 TemplateAdapter 逻辑
type WebhookChannelAdapter struct{}

func NewWebhookChannelAdapter() *WebhookChannelAdapter {
	return &WebhookChannelAdapter{}
}

func (a *WebhookChannelAdapter) Type() string { return "webhook" }

func (a *WebhookChannelAdapter) ValidateConfig(config map[string]interface{}) error {
	if _, ok := config["webhook_url"]; !ok {
		return fmt.Errorf("webhook_url is required")
	}
	return nil
}

func (a *WebhookChannelAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	cfg, err := channel.ParseConfig()
	if err != nil {
		return &ChannelSendResult{Error: fmt.Errorf("parse channel config: %w", err)}, err
	}

	if cfg.WebhookUrl == "" {
		return &ChannelSendResult{Error: fmt.Errorf("webhook_url is empty")}, fmt.Errorf("webhook_url is empty")
	}

	// 出站 SSRF 防护：与内容源抓取同一策略，禁止指向内网/受保护地址
	if guardErr := infra.OutboundGuard().CheckURL(cfg.WebhookUrl); guardErr != nil {
		err := fmt.Errorf("webhook_url 不允许指向内网或受保护地址: %w", guardErr)
		return &ChannelSendResult{Error: err}, err
	}

	// 获取 BotType 对应的 TemplateAdapter
	var ta *TemplateAdapter
	if cfg.BotTypeId > 0 {
		defaultMgr := GetDefaultManager()
		if defaultMgr != nil {
			ta = defaultMgr.Get(cfg.BotTypeId)
		}
	}

	// 构建 payload
	var payload []byte
	if ta != nil {
		mt := MsgTypeText
		if msgType != "" {
			mt = MsgType(msgType)
		} else if cfg.MsgType != "" {
			mt = MsgType(cfg.MsgType)
		}
		payload, err = ta.BuildPayload(content, mt, nil)
		if err != nil {
			// 降级为直接 JSON
			fb, _ := json.Marshal(map[string]string{"content": content})
			payload = fb
		}
	} else {
		payload = []byte(content)
	}

	// 构建 SecurityConfig
	secCfg := &SecurityConfig{
		SignSecret: cfg.SignSecret,
		Token:      cfg.Token,
	}
	if cfg.Keywords != "" {
		var kws []string
		if json.Unmarshal([]byte(cfg.Keywords), &kws) == nil {
			secCfg.Keywords = kws
		}
	}

	// 发送
	if ta != nil {
		result, sendErr := ta.SendWithDetail(ctx, cfg.WebhookUrl, payload, secCfg)
		sr := &ChannelSendResult{
			StatusCode:   result.StatusCode,
			ResponseBody: result.ResponseBody,
			RetryAfter:   result.RetryAfter,
			Error:        sendErr,
		}
		return sr, sendErr
	}

	// 无适配器时直接 POST
	statusCode, respBody, retryAfter, postErr := directPostChannel(ctx, cfg.WebhookUrl, payload)
	return &ChannelSendResult{
		StatusCode:   statusCode,
		ResponseBody: respBody,
		RetryAfter:   retryAfter,
		Error:        postErr,
	}, postErr
}

// directPostChannel 直接 POST JSON 到目标 URL（无适配器降级）
func directPostChannel(ctx context.Context, url string, payload []byte) (int, string, time.Duration, error) {
	statusCode, headers, respBody, err := httpDoWithHeader(ctx, "POST", url, payload, jsonHeaders)
	retryAfter := parseRetryAfterHeader(headers)
	if err != nil {
		return statusCode, respBody, retryAfter, fmt.Errorf("direct post failed: %w", err)
	}
	// HTTP 层失败：4xx/5xx 视为发送失败（与 SendWithDetail 语义一致）
	if statusCode >= 400 {
		return statusCode, respBody, retryAfter, fmt.Errorf("http status %d", statusCode)
	}
	return statusCode, respBody, retryAfter, nil
}

// TestConfig 实现 ConfigTester：校验 webhook_url 并回显
func (a *WebhookChannelAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.WebhookUrl == "" {
		return false, "webhook_url 为空"
	}
	return true, "Webhook URL 已配置: " + cfg.WebhookUrl
}
