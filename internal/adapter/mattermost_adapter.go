package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// MattermostAdapter Mattermost 服务端 REST API（POST /api/v4/posts）。
type MattermostAdapter struct{}

func NewMattermostAdapter() *MattermostAdapter { return &MattermostAdapter{} }

func (a *MattermostAdapter) Type() string { return "mattermost" }

func (a *MattermostAdapter) ValidateConfig(config map[string]interface{}) error {
	for _, k := range []string{"server_url", "access_token", "channel_id"} {
		if v, _ := config[k].(string); strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	return nil
}

func (a *MattermostAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.ServerUrl), "/")
	if base == "" || cfg.AccessToken == "" || cfg.ChannelId == "" {
		err := fmt.Errorf("server_url, access_token and channel_id are required")
		result.Error = err
		return result, err
	}

	endpoint := base + "/api/v4/posts"
	payload := map[string]interface{}{
		"channel_id": cfg.ChannelId,
		"message":    content,
	}
	body, _ := json.Marshal(payload)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + cfg.AccessToken,
	}
	result = doHTTPPostWithHeaders(ctx, endpoint, body, headers, start)
	if result.Error != nil {
		return result, result.Error
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		result.Error = fmt.Errorf("mattermost http %d: %s", result.StatusCode, result.ResponseBody)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *MattermostAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.ServerUrl == "" {
		return false, "Mattermost 地址为空"
	}
	if cfg.AccessToken == "" {
		return false, "Access Token 为空"
	}
	if cfg.ChannelId == "" {
		return false, "频道 ID 为空"
	}
	return true, "Mattermost 已配置，频道: " + cfg.ChannelId
}
