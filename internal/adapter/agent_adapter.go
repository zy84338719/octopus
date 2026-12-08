package adapter

import (
	"context"
	"errors"
)

// AgentChannelAdapter 智能体通知接入通道适配器。
// agent 类型通道是"入向"通道：zcode / codex / cc 等智能体平台在任务完成、
// 请求权限确认等需要人工介入的时机，向专属接入地址（POST /api/v2/webhook/alert/{token}）
// 推送通知，解析后由 WebhookService 扇出到配置的目标通道。
type AgentChannelAdapter struct{}

func NewAgentChannelAdapter() *AgentChannelAdapter {
	return &AgentChannelAdapter{}
}

func (a *AgentChannelAdapter) Type() string { return "agent" }

// ValidateConfig 校验接入配置：token 必填，至少一个目标投递通道
func (a *AgentChannelAdapter) ValidateConfig(config map[string]interface{}) error {
	return validateIngestChannelConfig(config)
}

// Send agent 通道不支持主动发送；通知投递由 WebhookService 走 ChannelDispatcher 完成
func (a *AgentChannelAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	err := errors.New("agent 通道仅用于接收智能体推送，不支持主动发送")
	return &ChannelSendResult{Error: err}, err
}
