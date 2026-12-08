package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// OneBotAdapter OneBot v11 HTTP API 通道（QQ 个人号/群，NapCat/Lagrange 等协议端）。
// 出站调用 {api_base}/send_group_msg 或 /send_private_msg；api_base 指向回环时
// 走本地 HTTP 客户端（不挂 SSRF 拨号），其余地址仍受出站防护约束。
type OneBotAdapter struct{}

func NewOneBotAdapter() *OneBotAdapter { return &OneBotAdapter{} }

func (a *OneBotAdapter) Type() string { return "onebot" }

func (a *OneBotAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["api_base"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("api_base is required")
	}
	if v, _ := config["target_id"].(string); strings.TrimSpace(v) == "" {
		return fmt.Errorf("target_id is required")
	}
	targetType, _ := config["target_type"].(string)
	if targetType != "" && targetType != "group" && targetType != "private" {
		return fmt.Errorf("target_type must be group or private")
	}
	return nil
}

type oneBotResponse struct {
	Status  string `json:"status"`
	RetCode int    `json:"retcode"`
	Message string `json:"message"`
	Wording string `json:"wording"`
}

func (a *OneBotAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	base := strings.TrimRight(strings.TrimSpace(cfg.ApiBase), "/")
	if base == "" {
		err := fmt.Errorf("api_base is required")
		result.Error = err
		return result, err
	}
	targetID := strings.TrimSpace(cfg.TargetId)
	if targetID == "" {
		err := fmt.Errorf("target_id is required")
		result.Error = err
		return result, err
	}
	targetType := strings.TrimSpace(cfg.TargetType)
	if targetType == "" {
		targetType = "group"
	}
	if targetType != "group" && targetType != "private" {
		err := fmt.Errorf("target_type must be group or private")
		result.Error = err
		return result, err
	}

	endpoint := base + "/send_private_msg"
	idKey := "user_id"
	if targetType == "group" {
		endpoint = base + "/send_group_msg"
		idKey = "group_id"
	}

	payload := map[string]interface{}{"message": content}
	if n, parseErr := strconv.ParseInt(targetID, 10, 64); parseErr == nil {
		payload[idKey] = n
	} else {
		payload[idKey] = targetID
	}
	body, _ := json.Marshal(payload)

	headers := map[string]string{"Content-Type": "application/json"}
	if cfg.AccessToken != "" {
		headers["Authorization"] = "Bearer " + cfg.AccessToken
	}

	client := sharedHttpClient
	if isLoopbackURL(base) {
		client = loopbackHTTPClient
	}
	statusCode, respHeaders, respBody, doErr := httpDoWithClient(ctx, client, http.MethodPost, endpoint, body, headers)
	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}
	if statusCode < 200 || statusCode >= 300 {
		result.Error = fmt.Errorf("onebot http %d: %s", statusCode, respBody)
		return result, result.Error
	}

	var resp oneBotResponse
	if json.Unmarshal([]byte(respBody), &resp) == nil {
		if resp.RetCode != 0 || strings.EqualFold(resp.Status, "failed") {
			msg := resp.Message
			if msg == "" {
				msg = resp.Wording
			}
			result.Error = fmt.Errorf("onebot send error: %d %s", resp.RetCode, msg)
			return result, result.Error
		}
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *OneBotAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if strings.TrimSpace(cfg.ApiBase) == "" {
		return false, "OneBot API 地址为空"
	}
	if strings.TrimSpace(cfg.TargetId) == "" {
		return false, "目标 ID 为空"
	}
	targetType := cfg.TargetType
	if targetType == "" {
		targetType = "group"
	}
	return true, "OneBot 已配置，目标: " + targetType + "/" + cfg.TargetId
}
