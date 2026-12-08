package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/oekit/pkg/encoding"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// WechatAppAdapter 通道适配器：企业微信应用消息
type WechatAppAdapter struct{}

func NewWechatAppAdapter() *WechatAppAdapter { return &WechatAppAdapter{} }

func (a *WechatAppAdapter) Type() string { return "wechat_app" }

func (a *WechatAppAdapter) ValidateConfig(config map[string]interface{}) error {
	if _, ok := config["corp_id"]; !ok {
		return fmt.Errorf("corp_id is required")
	}
	if _, ok := config["agent_id"]; !ok {
		return fmt.Errorf("agent_id is required")
	}
	if _, ok := config["secret"]; !ok {
		return fmt.Errorf("secret is required")
	}
	return nil
}

func (a *WechatAppAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	// 获取 access_token。缓存键含 secret 指纹：同一 corp 下多个应用（不同
	// corpsecret）不能共用 token；secret 轮换后也必须取新 token。
	accessToken, err := getOrFetchToken(ctx,
		"wechat_app:"+cfg.CorpId+":"+encoding.Sha256(cfg.Secret)[:16], 110*time.Minute,
		func(ctx context.Context) (string, error) {
			return a.fetchAccessToken(ctx, cfg.CorpId, cfg.Secret)
		})
	if err != nil {
		result.Error = err
		result.Duration = time.Since(start).Milliseconds()
		return result, err
	}

	// 构建消息体
	toUser := cfg.ToUser
	if toUser == "" {
		toUser = "@all"
	}

	var payload map[string]interface{}
	if msgType == "markdown" {
		payload = map[string]interface{}{
			"touser":  toUser,
			"msgtype": "markdown",
			"agentid": cfg.AgentId,
			"markdown": map[string]interface{}{
				"content": content,
			},
		}
	} else {
		payload = map[string]interface{}{
			"touser":  toUser,
			"msgtype": "text",
			"agentid": cfg.AgentId,
			"text": map[string]interface{}{
				"content": content,
			},
		}
	}

	payloadBytes, _ := json.Marshal(payload)

	// 发送
	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=%s", accessToken)
	result = doPostJSON(ctx, url, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "wechat_app")
	}
	return result, result.Error
}

func (a *WechatAppAdapter) fetchAccessToken(ctx context.Context, corpId, secret string) (string, error) {
	return fetchTokenGET(ctx, fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=%s&corpsecret=%s", corpId, secret))
}

// TestConfig 实现 ConfigTester
func (a *WechatAppAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.CorpId == "" {
		return false, "CorpID 为空"
	}
	return true, "WeChat App CorpID: " + cfg.CorpId
}
