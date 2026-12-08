package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// SatoriAdapter Satori 协议（HTTP API message.create）。
type SatoriAdapter struct{}

func NewSatoriAdapter() *SatoriAdapter { return &SatoriAdapter{} }

func (a *SatoriAdapter) Type() string { return "satori" }

func (a *SatoriAdapter) ValidateConfig(config map[string]interface{}) error {
	for _, k := range []string{"api_base", "token", "channel_id"} {
		if v, _ := config[k].(string); strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	return nil
}

func (a *SatoriAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.ApiBase), "/")
	channelID := strings.TrimSpace(cfg.ChannelId)
	if base == "" || cfg.Token == "" || channelID == "" {
		err := fmt.Errorf("api_base, token and channel_id are required")
		result.Error = err
		return result, err
	}

	endpoint := base + "/message.create"
	payload := map[string]interface{}{
		"channel_id": channelID,
		"content":    content,
	}
	body, _ := json.Marshal(payload)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + cfg.Token,
	}
	client := sharedHttpClient
	if isLoopbackURL(base) {
		client = loopbackHTTPClient
	}
	result = doHTTPPostWithHeadersUsing(ctx, client, endpoint, body, headers, start)
	if result.Error != nil {
		return result, result.Error
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		result.Error = fmt.Errorf("satori http %d: %s", result.StatusCode, result.ResponseBody)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *SatoriAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.ApiBase == "" {
		return false, "Satori API 地址为空"
	}
	if cfg.Token == "" {
		return false, "Token 为空"
	}
	if cfg.ChannelId == "" {
		return false, "Channel ID 为空"
	}
	return true, "Satori 已配置，Channel: " + cfg.ChannelId
}
