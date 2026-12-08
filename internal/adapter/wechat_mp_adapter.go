package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/oekit/pkg/encoding"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// WechatMpAdapter 通道适配器：微信公众号模板消息
type WechatMpAdapter struct{}

func NewWechatMpAdapter() *WechatMpAdapter { return &WechatMpAdapter{} }

func (a *WechatMpAdapter) Type() string { return "wechat_mp" }

func (a *WechatMpAdapter) ValidateConfig(config map[string]interface{}) error {
	if _, ok := config["app_id"]; !ok {
		return fmt.Errorf("app_id is required")
	}
	if _, ok := config["app_secret"]; !ok {
		return fmt.Errorf("app_secret is required")
	}
	if _, ok := config["template_id"]; !ok {
		return fmt.Errorf("template_id is required")
	}
	return nil
}

func (a *WechatMpAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	// 获取 access_token。缓存键含 secret 指纹：secret 轮换后必须取新 token。
	accessToken, err := getOrFetchToken(ctx,
		"wechat_mp:"+cfg.AppId+":"+encoding.Sha256(cfg.AppSecret)[:16], 110*time.Minute,
		func(ctx context.Context) (string, error) {
			return a.fetchAccessToken(ctx, cfg.AppId, cfg.AppSecret)
		})
	if err != nil {
		result.Error = err
		result.Duration = time.Since(start).Milliseconds()
		return result, err
	}

	toUser := cfg.ToUser
	if toUser == "" {
		err := fmt.Errorf("no recipient configured (to_user/openid required)")
		result.Error = err
		result.Duration = time.Since(start).Milliseconds()
		return result, err
	}

	// 构建模板消息
	payload := map[string]interface{}{
		"touser":      toUser,
		"template_id": cfg.TemplateId,
		"data": map[string]interface{}{
			"content": map[string]interface{}{
				"value": content,
			},
		},
	}
	if cfg.Url != "" {
		payload["url"] = cfg.Url
	}

	payloadBytes, _ := json.Marshal(payload)

	// 发送
	url := fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/message/template/send?access_token=%s", accessToken)
	result = doPostJSON(ctx, url, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "wechat_mp")
	}
	return result, result.Error
}

func (a *WechatMpAdapter) fetchAccessToken(ctx context.Context, appId, appSecret string) (string, error) {
	return fetchTokenGET(ctx, fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s", appId, appSecret))
}

// TestConfig 实现 ConfigTester
func (a *WechatMpAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.AppId == "" {
		return false, "AppID 为空"
	}
	return true, "WeChat MP AppID: " + cfg.AppId
}
