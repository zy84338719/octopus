package adapter

import (
	"context"
	"time"

	"github.com/oekit/pkg/cache"
)

// tokenCacheTTL 第三方 token 的默认缓存时长。实际写入用调用方给的
// expires_in（GetOrLoadWithSourceTTL 逐条覆盖）——本字段只用于开启后台清扫协程
// （cfg.TTL>0 才起），回收已过期条目。
const tokenCacheTTL = 30 * time.Minute

// tokenCacheMaxSize token 缓存条目上限（通道 × 账号维度）。超限按 FIFO 淘汰
// 最旧条目——token 维度随通道/账号增长只增不减，无上限会累积泄漏。
const tokenCacheMaxSize = 1024

// globalTokenCache 第三方 token 的进程内缓存（TTL 由调用方按 expires_in 给）。
//
// 回源按调用注入（pkg/cache SourceInjector，pkg#77 的设计形态——「token/凭据类
// 缓存，回源依赖 key 与调用上下文」）：fetchFn 与动态 TTL 在调用点给出，
// 缓存外不再自维护 key→source 表。
var globalTokenCache = cache.NewSingleFlightCache[string](cache.NewLocalCache[string](cache.LocalConfig[string]{
	TTL:     tokenCacheTTL,
	MaxSize: tokenCacheMaxSize,
}))

// getOrFetchToken 取缓存的 token；未命中则按 cacheKey 合并回源（同一 key 并发
// 只回源一次），按 ttl 写回缓存。ttl 为正时逐条覆盖回填有效期（第三方
// expires_in 口径）。
//
// pkg#692（pkg v0.72.0）起用 GetOrLoadWithSourceTTLKeyed：mergeKey 显式声明
// 「同 key 的回源语义等价」，包内 singleflight 按 (cacheKey, mergeKey) 合并——
// 此前补在 pkg#353 裁决（注入 source 不可比较，缺省不合并）之上的外挂
// singleflight.Flight 层退役。cacheKey 即「平台+账号」（dingtalk_work:<appKey>
// 等，见各适配器调用点），mergeKey 用同一个值即可。
func getOrFetchToken(ctx context.Context, cacheKey string, ttl time.Duration, fetchFn func(ctx context.Context) (string, error)) (string, error) {
	tok, err := globalTokenCache.GetOrLoadWithSourceTTLKeyed(ctx, cacheKey, cacheKey,
		func(ctx context.Context, _ string) (*string, time.Duration, error) {
			v, err := fetchFn(ctx)
			if err != nil {
				return nil, 0, err
			}
			return &v, ttl, nil
		}, 0)
	if err != nil {
		return "", err
	}
	if tok == nil {
		return "", nil
	}
	return *tok, nil
}
