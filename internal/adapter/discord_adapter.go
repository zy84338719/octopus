package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// DiscordAdapter Discord 通道适配器：支持 Webhook 和 Bot REST API 两种模式。
// Webhook 模式只需 webhook_url；Bot 模式需 bot_token + channel_id。
type DiscordAdapter struct{}

func NewDiscordAdapter() *DiscordAdapter { return &DiscordAdapter{} }

func (a *DiscordAdapter) Type() string { return "discord" }

func (a *DiscordAdapter) ValidateConfig(config map[string]interface{}) error {
	webhook, _ := config["webhook_url"].(string)
	botToken, _ := config["bot_token"].(string)
	if webhook == "" && botToken == "" {
		return fmt.Errorf("webhook_url or bot_token is required")
	}
	if botToken != "" {
		if v, _ := config["channel_id"].(string); v == "" {
			return fmt.Errorf("channel_id is required when using bot_token")
		}
	}
	return nil
}

func (a *DiscordAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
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
		return a.sendBot(ctx, cfg.BotToken, cfg.ChannelId, content, effective, start)
	}

	// Webhook 模式
	return a.sendWebhook(ctx, cfg.WebhookUrl, content, effective, start)
}

func (a *DiscordAdapter) sendWebhook(ctx context.Context, webhookURL, content, msgType string, start time.Time) (*ChannelSendResult, error) {
	result := &ChannelSendResult{}

	if guardErr := infra.OutboundGuard().CheckURL(webhookURL); guardErr != nil {
		err := fmt.Errorf("webhook_url 不允许指向内网或受保护地址: %w", guardErr)
		result.Error = err
		return result, err
	}

	payload, err := buildDiscordPayload(msgType, content)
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
	// Discord Webhook 返回 204 No Content 表示成功
	if statusCode != 200 && statusCode != 204 {
		result.Error = fmt.Errorf("discord webhook error: %d %s", statusCode, respBody)
		return result, result.Error
	}
	return result, nil
}

func (a *DiscordAdapter) sendBot(ctx context.Context, botToken, channelID, content, msgType string, start time.Time) (*ChannelSendResult, error) {
	result := &ChannelSendResult{}

	payload, err := buildDiscordPayload(msgType, content)
	if err != nil {
		result.Error = err
		return result, err
	}
	payloadBytes, _ := json.Marshal(payload)

	url := fmt.Sprintf("https://discord.com/api/v10/channels/%s/messages", channelID)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bot " + botToken,
	}
	statusCode, respHeaders, respBody, doErr := httpDoWithHeader(ctx, "POST", url, payloadBytes, headers)
	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}

	if statusCode < 200 || statusCode >= 300 {
		result.Error = fmt.Errorf("discord bot error: %d %s", statusCode, respBody)
		return result, result.Error
	}
	return result, nil
}

// buildDiscordPayload 构建 Discord 消息体。
// 内容若已是完整 Discord payload JSON（含 content/embeds 字段）则直接透传。
func buildDiscordPayload(msgType, content string) (map[string]interface{}, error) {
	// 尝试解析为完整 payload
	if len(content) > 0 && content[0] == '{' {
		var m map[string]interface{}
		if json.Unmarshal([]byte(content), &m) == nil {
			if _, ok := m["content"]; ok {
				return m, nil
			}
			if _, ok := m["embeds"]; ok {
				return m, nil
			}
		}
	}

	switch msgType {
	case "embed":
		var embed map[string]interface{}
		if err := json.Unmarshal([]byte(content), &embed); err != nil {
			return nil, fmt.Errorf("invalid embed JSON: %w", err)
		}
		return map[string]interface{}{
			"embeds": []interface{}{embed},
		}, nil
	default: // text
		return map[string]interface{}{
			"content": content,
		}, nil
	}
}

// TestConfig 实现 ConfigTester：Webhook 与 Bot Token 二选一
func (a *DiscordAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.WebhookUrl == "" && cfg.BotToken == "" {
		return false, "Webhook URL 与 Bot Token 均未配置"
	}
	if cfg.BotToken != "" && cfg.ChannelId == "" {
		return false, "Bot 模式缺少频道 ID"
	}
	return true, "Discord 通道已配置"
}
