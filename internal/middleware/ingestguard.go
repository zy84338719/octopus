package middleware

import (
	"context"
	"time"

	mw "github.com/oekit/middleware"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/keyedlimiter"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

// 免鉴权入向端点（/api/v2/webhook/alert/{token}、/api/v2/task/trigger/{token}）的入站限速：
// 按 token 维度令牌桶，超出返回 429 + Retry-After。防御目标是「有效 token 洪水积压
// pending 行」；伪造 token 命中通道快照即拒、无 DB 写，限速只是额外兜底。
//
// 桶表有内存上限：随机 token 洪水填满后，空闲条目按 TTL 惰性回收，
// 回收后仍满则拒绝未登记 token（正常部署 token 数量在个位~百位，永远触不到上限）。
// 速率经 infra 配置快照读取，Nacos 热更对已建桶即时生效。

const (
	// ingestBurst 允许的小突发条数（Alertmanager 分组聚合后可能一次推一批）
	ingestBurst = 20
	// ingestLimiterMaxEntries 桶表条目上限（随机 token 洪水下的内存护栏）
	ingestLimiterMaxEntries = 10000
	// ingestEntryIdleTTL 条目空闲回收时间
	ingestEntryIdleTTL = 10 * time.Minute
	// ingestDefaultPerMin 未取到配置时的默认限速，与 DispatchConfig.GetIngestRateLimitPerMin 对齐
	ingestDefaultPerMin = 120
)

// ingestRegistry 按 token 令牌桶注册表（keyedlimiter 收编原手搓桶表）
var ingestRegistry = keyedlimiter.New[string](ingestBurst, ingestDefaultPerMin,
	keyedlimiter.WithMaxEntries(ingestLimiterMaxEntries, 60),
	keyedlimiter.WithIdleTTL(ingestEntryIdleTTL),
)

// IngestRateLimit 入站限速中间件：按路径 token 令牌桶限速，
// 配置 dispatch.ingest_rate_limit_disabled=true 可整体关闭（仅限内网可信环境）。
func IngestRateLimit() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		cfg := infra.GetConfig() // 永不返 nil：零值兜底，热更原子生效（infra.Snapshot）
		if cfg.Dispatch.IngestRateLimitDisabled {
			c.Next(ctx)
			return
		}
		token := c.Param("token")
		perMin := cfg.Dispatch.GetIngestRateLimitPerMin()

		retryAfter, ok := acquireIngestSlot(token, perMin)
		if !ok {
			// 拒绝头口径单源（middleware#347）：Retry-After + X-RateLimit-Reset
			// 由库统一写，避免手抄版本漏 Reset/取整口径漂移。
			mw.SetRateLimitRejectHeaders(c, time.Duration(retryAfter)*time.Second)
			mw.ErrorResp(c, consts.StatusTooManyRequests, "ingest rate limit exceeded, retry later")
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

// acquireIngestSlot 非阻塞获取该 token 的入站配额。返回 (建议 Retry-After 秒数, 是否放行)。
func acquireIngestSlot(token string, perMin int) (int, bool) {
	return ingestRegistry.AllowWithRetryAfter(token, perMin)
}

// ResetIngestLimiters 清空入站限速桶（测试 fixture 用）
func ResetIngestLimiters() {
	ingestRegistry.Reset()
}
