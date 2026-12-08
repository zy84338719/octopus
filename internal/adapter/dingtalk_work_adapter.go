package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// DingtalkWorkAdapter 通道适配器：钉钉工作通知
type DingtalkWorkAdapter struct{}

func NewDingtalkWorkAdapter() *DingtalkWorkAdapter { return &DingtalkWorkAdapter{} }

func (a *DingtalkWorkAdapter) Type() string { return "dingtalk_work" }

func (a *DingtalkWorkAdapter) ValidateConfig(config map[string]interface{}) error {
	if _, ok := config["app_key"]; !ok {
		return fmt.Errorf("app_key is required")
	}
	if _, ok := config["app_secret_dt"]; !ok {
		return fmt.Errorf("app_secret_dt is required")
	}
	if _, ok := config["agent_id_dt"]; !ok {
		return fmt.Errorf("agent_id_dt is required")
	}
	return nil
}

func (a *DingtalkWorkAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	// 获取 access_token
	accessToken, err := getOrFetchToken(ctx, "dingtalk_work:"+cfg.AppKey, 110*time.Minute, func(ctx context.Context) (string, error) {
		return a.fetchAccessToken(ctx, cfg.AppKey, cfg.AppSecretDT)
	})
	if err != nil {
		result.Error = err
		result.Duration = time.Since(start).Milliseconds()
		return result, err
	}

	// 构建消息体
	var msg interface{}
	if msgType == "markdown" {
		msg = map[string]interface{}{
			"msgtype": "markdown",
			"markdown": map[string]interface{}{
				"title": "消息通知",
				"text":  content,
			},
		}
	} else {
		msg = map[string]interface{}{
			"msgtype": "text",
			"text": map[string]interface{}{
				"content": content,
			},
		}
	}

	url := fmt.Sprintf("https://oapi.dingtalk.com/topapi/message/corpconversation/asyncsend_v2?access_token=%s", accessToken)
	payload := map[string]interface{}{
		"agent_id":    cfg.AgentIdDT,
		"userid_list": "@all",
		"msg":         msg,
	}
	if cfg.DeptId != "" {
		payload["dept_id_list"] = cfg.DeptId
		delete(payload, "userid_list")
	}

	payloadBytes, _ := json.Marshal(payload)

	result = doPostJSON(ctx, url, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "dingtalk_work")
	}
	return result, result.Error
}

func (a *DingtalkWorkAdapter) fetchAccessToken(ctx context.Context, appKey, appSecret string) (string, error) {
	return fetchTokenPOST(ctx, "https://oapi.dingtalk.com/gettoken", map[string]string{
		"appkey":    appKey,
		"appsecret": appSecret,
	})
}

// TestConfig 实现 ConfigTester
func (a *DingtalkWorkAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.AppKey == "" {
		return false, "AppKey 为空"
	}
	return true, "DingTalk AppKey: " + cfg.AppKey
}
