// Package send 统一发送的 service 层入口：handler 只与本能交互，不直连 engine。
package send

import (
	"context"
	"errors"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/pkg"
)

// errSendNotReady 发送设施未初始化（dispatcher 由 svc 装配后发布到 engine.DefaultDispatcher）
var errSendNotReady = errors.New("send dispatcher not initialized")

// SendService 统一发送（同步路径，发送语义与重试/限流/幂等在 engine 内实现）
type SendService struct {
	dispatcher *engine.ChannelDispatcher
}

func NewSendService() *SendService {
	return &SendService{dispatcher: engine.DefaultDispatcher}
}

// Send 模板/内容发送到多通道
func (s *SendService) Send(ctx context.Context, req *engine.SendRequest) (*engine.SendResponse, error) {
	if s.dispatcher == nil {
		return nil, pkg.NewInternalError(errSendNotReady)
	}
	return s.dispatcher.Dispatch(ctx, req)
}

// SendQuick 免模板快速发送到单通道
func (s *SendService) SendQuick(ctx context.Context, channelId uint, content, msgType, uid, role string) (*engine.SendResult, error) {
	if s.dispatcher == nil {
		return nil, pkg.NewInternalError(errSendNotReady)
	}
	return s.dispatcher.SendQuick(ctx, channelId, content, msgType, uid, role)
}
