package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// DingTalkBotAdapter 钉钉群机器人通道（参考 lenye/pmsg 的消息语义）：
// access_token + 可选加签 secret，支持 text(@人)/link/markdown/actionCard/feedCard。
// 内容为完整消息 JSON（顶层含 msgtype）时直接透传，否则按默认类型包装。
type DingTalkBotAdapter struct{}

func NewDingTalkBotAdapter() *DingTalkBotAdapter { return &DingTalkBotAdapter{} }

func (a *DingTalkBotAdapter) Type() string { return "dingtalk_bot" }

func (a *DingTalkBotAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["access_token"].(string); v == "" {
		return fmt.Errorf("access_token is required")
	}
	return nil
}

func (a *DingTalkBotAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	u := "https://oapi.dingtalk.com/robot/send?access_token=" + url.QueryEscape(cfg.AccessToken)
	if cfg.SignSecret != "" {
		// 加签安全设置：URL 追加 timestamp + sign（参考钉钉官方协议与 pmsg 实现）
		timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
		sign := DingTalkSign(timestamp, cfg.SignSecret)
		u += "&timestamp=" + url.QueryEscape(timestamp) + "&sign=" + url.QueryEscape(sign)
	}

	payload, err := buildDingTalkPayload(msgType, cfg.MsgType, content)
	if err != nil {
		result.Error = err
		return result, err
	}
	payloadBytes, _ := json.Marshal(payload)

	result = doPostJSON(ctx, u, payloadBytes, start)
	if result.Error == nil {
		result.Error = checkBizCode(result.ResponseBody, "dingtalk_bot")
	}
	return result, result.Error
}

// buildDingTalkPayload 构建钉钉机器人消息载荷（参考 pmsg）：
//   - 内容已是完整消息 JSON（顶层含 msgtype）→ 直接透传
//   - markdown/text → {"msgtype": mt, mt: {"content": ...}}（text 额外支持 @人：
//     内容为 JSON 且含 at 字段时透传 at 信息）
//   - link/actionCard/feedCard → 内容须为该类型的完整 JSON（顶层不含 msgtype 亦可）
func buildDingTalkPayload(msgType, defaultType, content string) (map[string]interface{}, error) {
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			if _, ok := m["msgtype"]; ok {
				return m, nil // 完整消息 JSON
			}
			// 类型专属 JSON（如 link/actionCard/feedCard 载荷）：补 msgtype
			if msgType == "" || msgType == "markdown" || msgType == "text" {
				return nil, fmt.Errorf("内容为 JSON 但缺少 msgtype 字段，无法确定消息类型")
			}
			m["msgtype"] = msgType
			return m, nil
		}
	}

	effective := msgType
	if effective == "" {
		effective = defaultType
	}
	if effective == "" {
		effective = "markdown"
	}
	return map[string]interface{}{
		"msgtype": effective,
		effective: map[string]interface{}{"content": content},
	}, nil
}

// TestConfig 实现 ConfigTester
func (a *DingTalkBotAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.AccessToken == "" {
		return false, "Access Token 为空"
	}
	if cfg.SignSecret != "" {
		return true, "钉钉机器人已配置（加签模式）"
	}
	return true, "钉钉机器人已配置（自定义关键词/IP 白名单模式）"
}
