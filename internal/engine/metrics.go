package engine

import (
	"sync"

	"github.com/oekit/metrics"

	"github.com/prometheus/client_golang/prometheus"
)

// 发送链路业务指标，注册在 oekit metrics.Registry 上，随 /metrics 端点暴露。
// 指标名带 octopus_ 前缀，与 oekit 中间件自身采集的 http_* 指标区分。
var (
	metricSendTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "octopus_channel_send_total",
		Help: "通道发送结果计数（按最终结果统计，不含中间重试尝试）",
	}, []string{"channel_type", "status"})

	metricSendDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "octopus_channel_send_duration_seconds",
		Help:    "通道单次发送耗时（含重试的总耗时）",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"channel_type"})

	metricOutboxPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "octopus_outbox_pending",
		Help: "outbox 中待发送的消息数",
	})

	metricOutboxInflight = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "octopus_outbox_inflight",
		Help: "outbox 中已认领正在发送的消息数",
	})

	metricTicketsFiring = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "octopus_alert_tickets_firing",
		Help: "当前触发中的告警工单数",
	})

	metricSessionsWaiting = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "octopus_agent_sessions_waiting",
		Help: "待人工确认的 agent 会话数（waiting_permission/waiting_input）",
	})

	metricInboxUnread = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "octopus_inbox_unread",
		Help: "站内收件箱未读通知数（全用户合计）",
	})
)

var initEngineMetricsOnce sync.Once

// initEngineMetrics 注册业务指标。注册复用单源走 oekit metrics.RegisterReuse
// （metrics#100）：同名 collector 已注册时复用既有实例而不是 MustRegister
// panic——多 worker/测试夹具重复装配不再炸进程，指标也不会出现「fresh 未注册
// 进 Registry、写入黑洞」的静默丢数。
func initEngineMetrics() {
	initEngineMetricsOnce.Do(func() {
		metricSendTotal = metrics.RegisterReuse(metrics.Registry, metricSendTotal, metrics.WithReuseOwner("octopus"))
		metricSendDuration = metrics.RegisterReuse(metrics.Registry, metricSendDuration, metrics.WithReuseOwner("octopus"))
		metricOutboxPending = metrics.RegisterReuse(metrics.Registry, metricOutboxPending, metrics.WithReuseOwner("octopus"))
		metricOutboxInflight = metrics.RegisterReuse(metrics.Registry, metricOutboxInflight, metrics.WithReuseOwner("octopus"))
		metricTicketsFiring = metrics.RegisterReuse(metrics.Registry, metricTicketsFiring, metrics.WithReuseOwner("octopus"))
		metricSessionsWaiting = metrics.RegisterReuse(metrics.Registry, metricSessionsWaiting, metrics.WithReuseOwner("octopus"))
		metricInboxUnread = metrics.RegisterReuse(metrics.Registry, metricInboxUnread, metrics.WithReuseOwner("octopus"))
	})
}

// observeSendResult 记录一次通道发送的最终结果
func observeSendResult(channelType, status string, durationSec float64) {
	metricSendTotal.WithLabelValues(channelType, status).Inc()
	metricSendDuration.WithLabelValues(channelType).Observe(durationSec)
}
