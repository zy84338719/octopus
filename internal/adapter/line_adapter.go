package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// linePushURL LINE Messaging API push 端点（测试可替换）。
var linePushURL = "https://api.line.me/v2/bot/message/push"

// LineAdapter LINE 官方 Messaging API（Push Message）。
type LineAdapter struct{}

func NewLineAdapter() *LineAdapter { return &LineAdapter{} }

func (a *LineAdapter) Type() string { return "line" }

func (a *LineAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["channel_access_token"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("channel_access_token is required")
	}
	if v, _ := config["target_id"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("target_id is required")
	}
	return nil
}

func (a *LineAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	if strings.TrimSpace(cfg.ChannelAccessToken) == "" {
		err := fmt.Errorf("channel_access_token is required")
		result.Error = err
		return result, err
	}
	targetID := strings.TrimSpace(cfg.TargetId)
	if targetID == "" {
		err := fmt.Errorf("target_id is required")
		result.Error = err
		return result, err
	}

	payload := map[string]interface{}{
		"to": targetID,
		"messages": []map[string]interface{}{
			{"type": "text", "text": content},
		},
	}
	body, _ := json.Marshal(payload)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + cfg.ChannelAccessToken,
	}
	result = doHTTPPostWithHeaders(ctx, linePushURL, body, headers, start)
	if result.Error == nil && (result.StatusCode < 200 || result.StatusCode >= 300) {
		result.Error = fmt.Errorf("line http %d: %s", result.StatusCode, result.ResponseBody)
	}
	return result, result.Error
}

// TestConfig 实现 ConfigTester
func (a *LineAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.ChannelAccessToken == "" {
		return false, "Channel Access Token 为空"
	}
	if cfg.TargetId == "" {
		return false, "目标 ID 为空"
	}
	return true, "LINE 已配置，目标: " + cfg.TargetId
}
