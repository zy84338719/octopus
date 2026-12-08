package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

var (
	kookMessageURL       = "https://www.kookapp.cn/api/v3/message/create"
	kookDirectMessageURL = "https://www.kookapp.cn/api/v3/direct-message/create"
)

// KookAdapter KOOK 机器人（Kaiheila）频道/私聊消息。
type KookAdapter struct{}

func NewKookAdapter() *KookAdapter { return &KookAdapter{} }

func (a *KookAdapter) Type() string { return "kook" }

func (a *KookAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["token"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("token is required")
	}
	if v, _ := config["channel_id"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("channel_id is required")
	}
	targetType, _ := config["target_type"].(string)
	if targetType != "" && targetType != "group" && targetType != "person" {
		return fmt.Errorf("target_type must be group or person")
	}
	return nil
}

type kookResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (a *KookAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	if strings.TrimSpace(cfg.Token) == "" {
		err := fmt.Errorf("token is required")
		result.Error = err
		return result, err
	}
	targetID := strings.TrimSpace(cfg.ChannelId)
	if targetID == "" {
		err := fmt.Errorf("channel_id is required")
		result.Error = err
		return result, err
	}
	targetType := strings.TrimSpace(cfg.TargetType)
	if targetType == "" {
		targetType = "group"
	}

	msgTypeKook := 1 // 1=text, 9=KMarkdown
	effective := strings.ToLower(strings.TrimSpace(msgType))
	if effective == "" {
		effective = strings.ToLower(strings.TrimSpace(cfg.MsgType))
	}
	if effective == "kmarkdown" || effective == "markdown" {
		msgTypeKook = 9
	}

	endpoint := kookMessageURL
	if targetType == "person" || targetType == "private" {
		endpoint = kookDirectMessageURL
	} else if targetType != "group" {
		err := fmt.Errorf("target_type must be group or person")
		result.Error = err
		return result, err
	}

	payload := map[string]interface{}{
		"target_id": targetID,
		"content":   content,
		"type":      msgTypeKook,
	}
	body, _ := json.Marshal(payload)
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bot " + cfg.Token,
	}
	result = doHTTPPostWithHeaders(ctx, endpoint, body, headers, start)
	if result.Error != nil {
		return result, result.Error
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		result.Error = fmt.Errorf("kook http %d: %s", result.StatusCode, result.ResponseBody)
		return result, result.Error
	}
	var resp kookResponse
	if json.Unmarshal([]byte(result.ResponseBody), &resp) == nil && resp.Code != 0 {
		result.Error = fmt.Errorf("kook send error: %d %s", resp.Code, resp.Message)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *KookAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.Token == "" {
		return false, "KOOK Token 为空"
	}
	if cfg.ChannelId == "" {
		return false, "频道 ID 为空"
	}
	targetType := cfg.TargetType
	if targetType == "" {
		targetType = "group"
	}
	return true, "KOOK 已配置，目标: " + targetType + "/" + cfg.ChannelId
}
