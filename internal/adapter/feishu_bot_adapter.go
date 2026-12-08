package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// FeishuBotAdapter 飞书自定义机器人（群 Webhook）：纯发送，支持 text/post/interactive。
// 与 feishu_app（自建应用 SDK）的区别：无需应用凭证，仅需群机器人的 webhook 地址。
type FeishuBotAdapter struct{}

func NewFeishuBotAdapter() *FeishuBotAdapter { return &FeishuBotAdapter{} }

func (a *FeishuBotAdapter) Type() string { return "feishu_bot" }

func (a *FeishuBotAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["webhook_url"].(string); v == "" {
		return fmt.Errorf("webhook_url is required")
	}
	return nil
}

func (a *FeishuBotAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	if guardErr := infra.OutboundGuard().CheckURL(cfg.WebhookUrl); guardErr != nil {
		err := fmt.Errorf("webhook_url 不允许指向内网或受保护地址: %w", guardErr)
		result.Error = err
		return result, err
	}

	effective := msgType
	if effective == "" {
		effective = cfg.MsgType
	}
	if effective == "" {
		effective = "text"
	}

	// 构建消息体
	payload, err := buildFeishuBotPayload(effective, content)
	if err != nil {
		result.Error = err
		return result, err
	}

	// 签名校验（可选）
	if cfg.SignSecret != "" {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		sign := FeishuSign(timestamp, cfg.SignSecret)
		payload["timestamp"] = timestamp
		payload["sign"] = sign
	}

	payloadBytes, _ := json.Marshal(payload)

	result = doPostJSON(ctx, cfg.WebhookUrl, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "feishu_bot")
	}
	return result, result.Error
}

// buildFeishuBotPayload 构建飞书机器人消息体。
// 内容若已是完整飞书消息 JSON（含 msg_type 字段）则直接透传。
func buildFeishuBotPayload(msgType, content string) (map[string]interface{}, error) {
	// 尝试解析为完整消息体
	trimmed := len(content) > 0 && content[0] == '{'
	if trimmed {
		var m map[string]interface{}
		if json.Unmarshal([]byte(content), &m) == nil {
			if _, ok := m["msg_type"]; ok {
				return m, nil
			}
		}
	}

	switch msgType {
	case "interactive":
		var card map[string]interface{}
		if err := json.Unmarshal([]byte(content), &card); err != nil {
			return nil, fmt.Errorf("invalid interactive card JSON: %w", err)
		}
		return map[string]interface{}{
			"msg_type": "interactive",
			"card":     card,
		}, nil
	case "post":
		// 富文本：content 应为 post 结构 JSON
		var post map[string]interface{}
		if err := json.Unmarshal([]byte(content), &post); err != nil {
			return nil, fmt.Errorf("invalid post JSON: %w", err)
		}
		return map[string]interface{}{
			"msg_type": "post",
			"content":  map[string]interface{}{"post": post},
		}, nil
	default: // text
		return map[string]interface{}{
			"msg_type": "text",
			"content":  map[string]interface{}{"text": content},
		}, nil
	}
}

// TestConfig 实现 ConfigTester
func (a *FeishuBotAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.WebhookUrl == "" {
		return false, "Webhook 地址为空"
	}
	if cfg.SignSecret != "" {
		return true, "飞书群机器人已配置（加签模式）"
	}
	return true, "飞书群机器人已配置"
}
