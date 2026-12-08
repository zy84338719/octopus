package adapter

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yi-nology/octopus/pkg/channelcfg"
)

// QQ 官方机器人 API：Token 走 bots.qq.com，消息走 api.sgroup.qq.com。
// 变量化便于测试替换为 httptest。
var (
	qqOfficialTokenURL = "https://bots.qq.com/app/getAppAccessToken"
	qqOfficialAPIBase  = "https://api.sgroup.qq.com"
	qqOfficialMsgSeq   atomic.Uint64
)

// QQOfficialAdapter QQ 官方机器人（频道/群/单聊）。
// 文本消息；group/c2c 走 v2 接口并带 msg_seq，channel 走 /channels/{id}/messages。
type QQOfficialAdapter struct{}

func NewQQOfficialAdapter() *QQOfficialAdapter { return &QQOfficialAdapter{} }

func (a *QQOfficialAdapter) Type() string { return "qq_official" }

func (a *QQOfficialAdapter) ValidateConfig(config map[string]interface{}) error {
	for _, k := range []string{"app_id", "app_secret", "target_id"} {
		if v, _ := config[k].(string); strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	targetType, _ := config["target_type"].(string)
	switch targetType {
	case "", "channel", "group", "c2c":
		return nil
	default:
		return fmt.Errorf("target_type must be channel, group or c2c")
	}
}

type qqOfficialTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (a *QQOfficialAdapter) fetchToken(ctx context.Context, appID, appSecret string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"appId":        appID,
		"clientSecret": appSecret,
	})
	statusCode, respBody, err := httpDo(ctx, http.MethodPost, qqOfficialTokenURL, body, jsonHeaders)
	if err != nil {
		return "", fmt.Errorf("get qq official token failed: %w", err)
	}
	if statusCode < 200 || statusCode >= 300 {
		return "", fmt.Errorf("get qq official token http %d: %s", statusCode, respBody)
	}
	var resp qqOfficialTokenResponse
	if json.Unmarshal([]byte(respBody), &resp) != nil || resp.AccessToken == "" {
		return "", fmt.Errorf("get qq official token failed: %s", respBody)
	}
	return resp.AccessToken, nil
}

func (a *QQOfficialAdapter) accessToken(ctx context.Context, appID, appSecret string) (string, error) {
	sum := sha256.Sum256([]byte(appSecret))
	cacheKey := fmt.Sprintf("qq_official:%s:%x", appID, sum[:8])
	return getOrFetchToken(ctx, cacheKey, time.Hour, func(ctx context.Context) (string, error) {
		return a.fetchToken(ctx, appID, appSecret)
	})
}

func (a *QQOfficialAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}
	if cfg.AppId == "" || cfg.AppSecret == "" {
		err := fmt.Errorf("app_id and app_secret are required")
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
		targetType = "channel"
	}

	token, err := a.accessToken(ctx, cfg.AppId, cfg.AppSecret)
	if err != nil {
		result.Error = err
		return result, err
	}

	var endpoint string
	payload := map[string]interface{}{
		"content":  content,
		"msg_type": 0,
	}
	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "QQBot " + token,
	}
	switch targetType {
	case "channel":
		endpoint = qqOfficialAPIBase + "/channels/" + url.PathEscape(targetID) + "/messages"
		headers["X-Union-Appid"] = cfg.AppId
	case "group":
		endpoint = qqOfficialAPIBase + "/v2/groups/" + url.PathEscape(targetID) + "/messages"
		payload["msg_seq"] = int(qqOfficialMsgSeq.Add(1))
	case "c2c":
		endpoint = qqOfficialAPIBase + "/v2/users/" + url.PathEscape(targetID) + "/messages"
		payload["msg_seq"] = int(qqOfficialMsgSeq.Add(1))
	default:
		err := fmt.Errorf("target_type must be channel, group or c2c")
		result.Error = err
		return result, err
	}
	if cfg.MsgId != "" {
		payload["msg_id"] = cfg.MsgId
	}

	body, _ := json.Marshal(payload)
	statusCode, respHeaders, respBody, doErr := httpDoWithHeader(ctx, http.MethodPost, endpoint, body, headers)
	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}
	if statusCode < 200 || statusCode >= 300 {
		result.Error = fmt.Errorf("qq official http %d: %s", statusCode, respBody)
		return result, result.Error
	}
	if err := checkBizCode(respBody, "qq_official"); err != nil {
		result.Error = err
		return result, err
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *QQOfficialAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.AppId == "" || cfg.AppSecret == "" {
		return false, "App ID / App Secret 为空"
	}
	if cfg.TargetId == "" {
		return false, "目标 ID 为空"
	}
	targetType := cfg.TargetType
	if targetType == "" {
		targetType = "channel"
	}
	return true, "QQ 官方机器人已配置，目标: " + targetType + "/" + cfg.TargetId
}
