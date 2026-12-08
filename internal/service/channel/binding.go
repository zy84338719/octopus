package channel

// 微信 ClawBot 扫码绑定流程：取二维码 → 轮询状态 → confirmed 时持久化 bot_token 并触发长轮询。

import (
	"context"
	"encoding/json"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/pkg"
	"github.com/zy84338719/octopus/pkg/weixinclaw"
)

// ---- 微信 ClawBot 扫码绑定 ----

// WeixinClawQRCodeView 二维码视图
type WeixinClawQRCodeView struct {
	QRCode string `json:"qrcode"` // 扫码会话标识（轮询用）
	URL    string `json:"url"`    // 二维码内容（前端渲染为二维码图片）
}

// WeixinClawQRCode 获取绑定二维码（iLink 登录二维码的 URL 内容）
func (s *ChannelService) WeixinClawQRCode(ctx context.Context, id uint, uid, role string) (*WeixinClawQRCodeView, error) {
	ch, err := s.findChannelForBind(ctx, id, uid, role)
	if err != nil {
		return nil, err
	}
	cfg, err := ch.ParseConfig()
	if err != nil {
		return nil, err
	}
	if cfg.BotToken != "" {
		return nil, pkg.NewBadRequest("该通道已绑定，如需重新绑定请先确认")
	}
	client := weixinclaw.NewClient("")
	qr, err := client.GetQRCode(ctx)
	if err != nil {
		return nil, err
	}
	return &WeixinClawQRCodeView{QRCode: qr.QRCode, URL: qr.URL}, nil
}

// WeixinClawQRCodePNG 二维码 PNG 图片（URL 内容编码为二维码）
func (s *ChannelService) WeixinClawQRCodePNG(ctx context.Context, id uint, uid, role string) ([]byte, error) {
	view, err := s.WeixinClawQRCode(ctx, id, uid, role)
	if err != nil {
		return nil, err
	}
	return qrcode.Encode(view.URL, qrcode.Medium, 256)
}

// WeixinClawBindStatus 轮询扫码状态；confirmed 时自动持久化 bot_token 并触发长轮询启动
func (s *ChannelService) WeixinClawBindStatus(ctx context.Context, id uint, qrcode string, uid, role string) (string, error) {
	ch, err := s.findChannelForBind(ctx, id, uid, role)
	if err != nil {
		return "", err
	}
	cfg, err := ch.ParseConfig()
	if err != nil {
		return "", err
	}
	client := weixinclaw.NewClient("")
	st, err := client.QRCodeStatus(ctx, qrcode)
	if err != nil {
		return "", err
	}
	if st.Status == "confirmed" && st.BotToken != "" {
		cfg.BotToken = st.BotToken
		ch.Config = marshalCfg(cfg)
		if err := ch.EncryptSensitive(); err != nil {
			return "", err
		}
		if err := s.repo.Channel.Update(ctx, ch); err != nil {
			return "", err
		}
		weixinclaw.DefaultManager.Reconcile(ctx)
	}
	return st.Status, nil
}

func marshalCfg(cfg *models.ChannelConfig) string {
	b, _ := json.Marshal(cfg)
	return string(b)
}

func (s *ChannelService) findChannelForBind(ctx context.Context, id uint, uid, role string) (*models.Channel, error) {
	ch, err := s.repo.Channel.FindByIdAndScope(ctx, id, uid, role)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrChannelNotFound
	}
	if err := ch.DecryptSensitive(); err != nil {
		return nil, err
	}
	return ch, nil
}
