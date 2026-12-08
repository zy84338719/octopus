package middleware

import (
	"context"
	"strings"
	"time"

	mw "github.com/oekit/middleware"
	"github.com/zy84338719/octopus/internal/keyedlimiter"
	apikeysvc "github.com/zy84338719/octopus/internal/service/apikey"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

// APIKeyAuth 集成方使用面（/api/v2/ext/*）的 X-API-Key 凭证鉴权。
// 网关对该前缀 skip_auth 后由本中间件接管认证：
//  1. 先剥掉入站 X-Auth-* 头——skip_auth 路径网关不鉴权，客户端可伪造这些头，
//     必须在注入自身身份前清场，防止越权为 admin（X-Auth-Role-IDs）
//  2. 前缀定位 + 常数时间哈希比对（service.VerifyKey），无效/停用同一 401 语义
//  3. 按 key 限流（key.RateLimitPerMin，默认 60 次/分钟），超限 429 + Retry-After
//  4. 身份注入走 OverrideTrustedClaims（middleware#136）：同 key 写回 claims
//     （ctx + RequestContext 双写）+ 覆写时自动剥离身份头（清场与注入一体）+
//     IsAdmin 按启动期口径重算——下游 handler 的 GetUserId/scope 逻辑零改动；
//     身份链未注册时 fail-closed（401，覆写口不凭空造身份）
func APIKeyAuth() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		raw := strings.TrimSpace(string(c.GetHeader("X-API-Key")))
		if raw == "" {
			// 兼容 Bearer 形式：Authorization: Bearer ok_xxx
			if auth := string(c.GetHeader("Authorization")); strings.HasPrefix(auth, "Bearer ") {
				raw = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if raw == "" {
			mw.ErrorResp(c, consts.StatusUnauthorized, "X-API-Key header is required")
			c.Abort()
			return
		}

		// 防伪造第一道：清掉客户端自带的可信身份头（库内 identity 头在覆写时
		// 再剥一次；Is-Admin/MCP 两头不在 identity 配置面，此处一并清场）
		for _, h := range []string{"X-Auth-User-ID", "X-Auth-Username", "X-Auth-Role-IDs", "X-Auth-Is-Admin", "X-Auth-MCP"} {
			c.Request.Header.Del(h)
		}

		svc := apikeysvc.NewApiKeyService()
		key, err := svc.VerifyKey(ctx, raw)
		if err != nil {
			mw.ErrorResp(c, consts.StatusUnauthorized, "invalid api key")
			c.Abort()
			return
		}

		if retryAfter, ok := acquireAPIKeySlot(key.ID, key.RateLimitPerMin); !ok {
			// 拒绝头口径单源（middleware#347）：Retry-After + X-RateLimit-Reset
			mw.SetRateLimitRejectHeaders(c, time.Duration(retryAfter)*time.Second)
			mw.ErrorResp(c, consts.StatusTooManyRequests, "api key rate limit exceeded")
			c.Abort()
			return
		}

		// 覆写身份 = key 归属人（Roles 置空：集成方 key 不携带角色，IsAdmin
		// 由库按启动期口径重算恒 false——覆写口不提供绕过 admin 判定的通道）
		newCtx, ok := mw.OverrideTrustedClaims(ctx, c, mw.TrustedClaims{UserID: key.Uid})
		if !ok {
			// 身份链未注册（装配错误）或已被覆写（链内二次注入）：fail-closed
			mw.ErrorResp(c, consts.StatusUnauthorized, "identity override unavailable")
			c.Abort()
			return
		}
		svc.TouchLastUsed(ctx, key.ID)
		c.Next(newCtx)
	}
}

// ─── 按 key 令牌桶（keyedlimiter 收编原手搓桶表）──────────

const apiKeyBurst = 10

// apiKeyRegistry 按 key 令牌桶注册表：配额来自 key.RateLimitPerMin（0 = 默认 60），
// 配额变更换桶即时生效
var apiKeyRegistry = keyedlimiter.New[uint](apiKeyBurst, apikeysvc.DefaultRateLimitPerMin)

func acquireAPIKeySlot(keyID uint, perMin int) (int, bool) {
	return apiKeyRegistry.AllowWithRetryAfter(keyID, perMin)
}

// ResetAPIKeyLimiters 清空 key 限流桶（测试用）
func ResetAPIKeyLimiters() {
	apiKeyRegistry.Reset()
}
