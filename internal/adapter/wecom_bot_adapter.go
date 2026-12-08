package adapter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/oekit/authx/hash"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// WecomBotAdapter 企业微信智能机器人（群机器人 webhook）：发送 text/markdown/
// template_card 等消息。与 wechat_app（自建应用）的区别：无需企业应用凭证，
// 仅需机器人的 webhook 地址；后续回调（@消息/卡片事件）在此通道上扩展。
type WecomBotAdapter struct{}

func NewWecomBotAdapter() *WecomBotAdapter { return &WecomBotAdapter{} }

func (a *WecomBotAdapter) Type() string { return "wecom_bot" }

func (a *WecomBotAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["webhook_url"].(string); v == "" {
		return fmt.Errorf("webhook_url is required")
	}
	return nil
}

func (a *WecomBotAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	effective := msgType
	if effective == "" {
		effective = cfg.MsgType
	}
	if effective == "" {
		effective = "markdown"
	}

	payload, err := buildWecomPayload(effective, content)
	if err != nil {
		result.Error = err
		return result, err
	}
	payloadBytes, _ := json.Marshal(payload)

	result = doPostJSON(ctx, cfg.WebhookUrl, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "wecom_bot")
	}
	return result, result.Error
}

// buildWecomPayload 构建企微机器人消息载荷：
//   - 内容已是完整消息 JSON（顶层含 msgtype）→ 直接透传（支持 news/file/template_card 等全部类型）
//   - msg_type=image 且内容为纯 base64 → 自动计算 md5 组装 image 载荷
//   - 其余按 {msgtype: mt, mt: {content: ...}} 包装
func buildWecomPayload(msgType, content string) (map[string]interface{}, error) {
	if isWecomPayloadJSON(content) {
		var payload map[string]interface{}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return nil, fmt.Errorf("invalid wecom payload json: %w", err)
		}
		return payload, nil
	}

	if msgType == "image" {
		return map[string]interface{}{
			"msgtype": "image",
			"image": map[string]string{
				"base64": base64.StdEncoding.EncodeToString([]byte(content)),
				"md5":    hash.Md5Hex(content),
			},
		}, nil
	}

	return map[string]interface{}{
		"msgtype": msgType,
		msgType:   map[string]interface{}{"content": content},
	}, nil
}

// isWecomPayloadJSON 内容是否已是完整企微消息体（顶层含 msgtype/msg_type 字段）
func isWecomPayloadJSON(content string) bool {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
		return false
	}
	_, has1 := m["msgtype"]
	_, has2 := m["msg_type"]
	return has1 || has2
}

// TestConfig 实现 ConfigTester：主动触达依赖 Webhook；WS 凭证（bot_id/bot_secret）决定入站接收
func (a *WecomBotAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.WebhookUrl == "" {
		return false, "Webhook 地址为空（主动触达依赖）"
	}
	if cfg.BotID != "" && cfg.BotSecret != "" {
		return true, "企业微信机器人已配置（Webhook 触达 + WS 双向接收）"
	}
	return true, "企业微信机器人已配置（仅 Webhook 触达，未启用 WS 接收）"
}
