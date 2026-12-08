package adapter

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/pkg/channelcfg"
	"github.com/zy84338719/octopus/pkg/telegram"
)

// TelegramAdapter Telegram Bot 通道适配器。
// 出站经 telegram.DefaultManager 或直接调用 sendMessage API；
// 入站长轮询由 telegram.DefaultManager 托管（svc 启动时 Reconcile）。
type TelegramAdapter struct{}

func NewTelegramAdapter() *TelegramAdapter { return &TelegramAdapter{} }

func (a *TelegramAdapter) Type() string { return "telegram" }

func (a *TelegramAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["bot_token"].(string); v == "" {
		return fmt.Errorf("bot_token is required")
	}
	if v, _ := config["chat_id"].(string); v == "" {
		return fmt.Errorf("chat_id is required")
	}
	return nil
}

func (a *TelegramAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	if cfg.BotToken == "" {
		err := fmt.Errorf("bot_token is required")
		result.Error = err
		return result, err
	}

	chatID, err := telegram.ParseChatID(cfg.ChatId)
	if err != nil {
		err := fmt.Errorf("invalid chat_id: %w", err)
		result.Error = err
		return result, err
	}

	parseMode := cfg.ParseMode
	if parseMode == "" {
		parseMode = "HTML"
	}

	client := telegram.NewClient(cfg.BotToken)
	msg, sendErr := client.SendMessage(ctx, chatID, content, parseMode)
	if sendErr != nil {
		result.Error = sendErr
		return result, sendErr
	}
	if msg != nil {
		result.ResponseBody = fmt.Sprintf(`{"message_id":%d}`, msg.MessageID)
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *TelegramAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.BotToken == "" {
		return false, "Bot Token 为空"
	}
	if cfg.ChatId == "" {
		return false, "Chat ID 为空"
	}
	return true, "Telegram Bot 已配置，目标: " + cfg.ChatId
}
