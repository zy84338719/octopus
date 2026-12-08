package engine

import (
	"encoding/json"

	"github.com/zy84338719/octopus/internal/keyedlimiter"
)

// 各通道类型的默认发送限流（条/分钟），对齐各 IM 平台公开的频控上限：
// 钉钉/企微群机器人 20 条/分钟，飞书自定义机器人 100 条/分钟，其余取保守默认值。
var defaultChannelRatePerMin = map[string]int{
	"dingtalk_bot": 20,
	"wecom_bot":    20,
	"feishu_bot":   100,
	"feishu_app":   100,
}

// fallbackChannelRatePerMin 未配置限流的通道类型的兜底默认值
const fallbackChannelRatePerMin = 60

// channelRateRegistry 按通道 ID 惰性建桶（进程内；限流目的是平滑对上游平台的请求节奏）。
// burst 允许 5 条小突发，超出后严格按每分钟配额平滑放行；
// 通道配置 rate_limit_per_min 变更后换桶即时生效。
var channelRateRegistry = keyedlimiter.New[uint](5, fallbackChannelRatePerMin)

// acquireChannelSendSlot 非阻塞获取通道发送配额；拿不到说明该通道已到频控上限，
// 返回 false，调用方按可重试错误处理（同步路径退避重试，异步路径顺延 next_retry_at）。
func acquireChannelSendSlot(channelId uint, channelType string, cfgRateLimitPerMin int) bool {
	perMin := cfgRateLimitPerMin
	if perMin <= 0 {
		perMin = defaultChannelRatePerMin[channelType]
	}
	return channelRateRegistry.Allow(channelId, perMin)
}

// ResetChannelLimiters 清空全部通道限流桶（测试 fixture 与运维手动复位用）
func ResetChannelLimiters() {
	channelRateRegistry.Reset()
}

// parseRateLimitPerMin 从通道配置 JSON 中取 rate_limit_per_min（解析失败按 0 处理 = 用默认值）
func parseRateLimitPerMin(cfgJSON string) int {
	if cfgJSON == "" {
		return 0
	}
	var cfg struct {
		RateLimitPerMin int `json:"rate_limit_per_min"`
	}
	if json.Unmarshal([]byte(cfgJSON), &cfg) != nil {
		return 0
	}
	return cfg.RateLimitPerMin
}
