package adapter

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// WeixinClawAdapter 微信 ClawBot（iLink 个人号）交互机器人通道。
// 出站经 Manager.SendTo（复用该联系人最近的 context_token），
// 入站长轮询由 weixinclaw.Manager 托管（svc 启动时 Reconcile）。
type WeixinClawAdapter struct{}

func NewWeixinClawAdapter() *WeixinClawAdapter { return &WeixinClawAdapter{} }

func (a *WeixinClawAdapter) Type() string { return "weixin_claw" }

func (a *WeixinClawAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["to_user_id"].(string); v == "" {
		return fmt.Errorf("to_user_id is required")
	}
	return nil
}

func (a *WeixinClawAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	cfg, err := channel.ParseConfig()
	if err != nil {
		return &ChannelSendResult{Error: err}, err
	}
	if cfg.BotToken == "" {
		err := fmt.Errorf("weixin_claw 通道尚未扫码绑定（bot_token 为空）")
		return &ChannelSendResult{Error: err}, err
	}
	if err := weixinClawSend(ctx, cfg.BotToken, cfg.ToUserID, content); err != nil {
		return &ChannelSendResult{Error: err}, err
	}
	return &ChannelSendResult{}, nil
}

// weixinClawSend 由 weixinclaw.Manager 注入（避免 adapter → manager 循环依赖），
// svc 初始化时通过 adapter.SetWeixinClawSender 设置。
var weixinClawSend = func(ctx context.Context, botToken, toUserID, text string) error {
	return fmt.Errorf("weixinclaw sender not initialized")
}

// SetWeixinClawSender 注入发送实现
func SetWeixinClawSender(fn func(ctx context.Context, botToken, toUserID, text string) error) {
	weixinClawSend = fn
}

// TestConfig 实现 ConfigTester
func (a *WeixinClawAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.BotToken == "" {
		return false, "尚未扫码绑定（bot_token 为空）"
	}
	return true, "微信 ClawBot 已绑定，触达目标: " + cfg.ToUserID
}
