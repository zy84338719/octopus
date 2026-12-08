package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// slackChatPostURL Bot 模式的 chat.postMessage 端点（包级变量：测试可替换指向 httptest；
// 生产不改）。
var slackChatPostURL = "https://slack.com/api/chat.postMessage"

// SlackAdapter Slack 通道适配器：支持 Incoming Webhook 和 Bot API（chat.postMessage）两种模式。
// Webhook 模式只需 webhook_url；Bot 模式需 bot_token + channel。
type SlackAdapter struct{}

func NewSlackAdapter() *SlackAdapter { return &SlackAdapter{} }

func (a *SlackAdapter) Type() string { return "slack" }

func (a *SlackAdapter) ValidateConfig(config map[string]interface{}) error {
	webhook, _ := config["webhook_url"].(string)
	botToken, _ := config["bot_token"].(string)
	if webhook == "" && botToken == "" {
		return fmt.Errorf("webhook_url or bot_token is required")
	}
	if botToken != "" {
		if v, _ := config["channel"].(string); v == "" {
			return fmt.Errorf("channel is required when using bot_token")
		}
	}
	return nil
}

func (a *SlackAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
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
		effective = "text"
	}

	// Bot 模式
	if cfg.BotToken != "" {
		return a.sendBot(ctx, cfg.BotToken, cfg.Channel, content, effective, start)
	}

	// Webhook 模式
	return a.sendWebhook(ctx, cfg.WebhookUrl, content, effective, start)
}

func (a *SlackAdapter) sendWebhook(ctx context.Context, webhookURL, content, msgType string, start time.Time) (*ChannelSendResult, error) {
	result := &ChannelSendResult{}

	if guardErr := infra.OutboundGuard().CheckURL(webhookURL); guardErr != nil {
		err := fmt.Errorf("webhook_url 不允许指向内网或受保护地址: %w", guardErr)
		result.Error = err
		return result, err
	}

	payload, err := buildSlackPayload(msgType, content)
	if err != nil {
		result.Error = err
		return result, err
	}
	payloadBytes, _ := json.Marshal(payload)

	statusCode, respHeaders, respBody, doErr := httpDoWithHeader(ctx, "POST", webhookURL, payloadBytes, jsonHeaders)
	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}
	// Webhook 返回 "ok" 表示成功
	if statusCode != 200 {
		result.Error = fmt.Errorf("slack webhook error: %s", respBody)
		return result, result.Error
	}
	return result, nil
}

func (a *SlackAdapter) sendBot(ctx context.Context, botToken, channel, content, msgType string, start time.Time) (*ChannelSendResult, error) {
	result := &ChannelSendResult{}

	payload, err := buildSlackPayload(msgType, content)
	if err != nil {
		result.Error = err
		return result, err
	}
	payload["channel"] = channel
	payloadBytes, _ := json.Marshal(payload)

	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + botToken,
	}
	statusCode, respHeaders, respBody, doErr := httpDoWithHeader(ctx, "POST", slackChatPostURL, payloadBytes, headers)
	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}

	var resp slackAPIResp
	if json.Unmarshal([]byte(respBody), &resp) == nil && !resp.OK {
		result.Error = fmt.Errorf("slack bot error: %s", resp.Error)
		return result, result.Error
	}
	return result, nil
}

// buildSlackPayload 构建 Slack 消息体。
// 内容若已是完整 Slack payload JSON（含 text/blocks 字段）则直接透传。
func buildSlackPayload(msgType, content string) (map[string]interface{}, error) {
	// 尝试解析为完整 payload
	if len(content) > 0 && content[0] == '{' {
		var m map[string]interface{}
		if json.Unmarshal([]byte(content), &m) == nil {
			if _, ok := m["text"]; ok {
				return m, nil
			}
			if _, ok := m["blocks"]; ok {
				return m, nil
			}
		}
	}

	switch msgType {
	case "mrkdwn":
		return map[string]interface{}{
			"text":   content,
			"mrkdwn": true,
		}, nil
	case "blocks":
		var blocks []interface{}
		if err := json.Unmarshal([]byte(content), &blocks); err != nil {
			return nil, fmt.Errorf("invalid blocks JSON: %w", err)
		}
		return map[string]interface{}{
			"blocks": blocks,
		}, nil
	default: // text
		return map[string]interface{}{
			"text": content,
		}, nil
	}
}

type slackAPIResp struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// TestConfig 实现 ConfigTester：Webhook 与 Bot Token 二选一
func (a *SlackAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.WebhookUrl == "" && cfg.BotToken == "" {
		return false, "Webhook URL 与 Bot Token 均未配置"
	}
	if cfg.BotToken != "" && cfg.Channel == "" {
		return false, "Bot 模式缺少目标频道"
	}
	return true, "Slack 通道已配置"
}
