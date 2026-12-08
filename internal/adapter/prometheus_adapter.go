package adapter

import (
	"context"
	"errors"
)

// PrometheusChannelAdapter 告警接入通道适配器。
// prometheus 类型通道是"入向"通道：它不主动发送消息，而是提供一个专属接入地址
// （POST /api/v2/webhook/alert/{token}）接收 Prometheus Alertmanager / Grafana
// 的告警推送，解析后由 WebhookService 扇出到配置的目标通道。
type PrometheusChannelAdapter struct{}

func NewPrometheusChannelAdapter() *PrometheusChannelAdapter {
	return &PrometheusChannelAdapter{}
}

func (a *PrometheusChannelAdapter) Type() string { return "prometheus" }

// ValidateConfig 校验接入配置：token 必填，至少一个目标投递通道
func (a *PrometheusChannelAdapter) ValidateConfig(config map[string]interface{}) error {
	return validateIngestChannelConfig(config)
}

// Send prometheus 通道不支持主动发送；告警投递由 WebhookService 走 ChannelDispatcher 完成
func (a *PrometheusChannelAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	err := errors.New("prometheus 通道仅用于接收告警推送，不支持主动发送")
	return &ChannelSendResult{Error: err}, err
}
