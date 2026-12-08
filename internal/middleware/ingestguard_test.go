package middleware

import (
	"strconv"
	"testing"
)

// 空闲回收（TTL 驱逐）语义由 oekit/concurrency/ratelimit 库侧契约测试覆盖；
// 本文件锁定 octopus 消费语义：burst 放行/拒绝、token 隔离、速率热更换桶、表满护栏。

func TestAcquireIngestSlotBurstLimit(t *testing.T) {
	ResetIngestLimiters()
	// burst 20：前 20 次放行，第 21 次拒绝（补充速率远慢于瞬时消耗）
	for i := 0; i < ingestBurst; i++ {
		if retry, ok := acquireIngestSlot("tok-a", 120); !ok {
			t.Fatalf("request %d should pass, got retryAfter=%d", i+1, retry)
		}
	}
	retry, ok := acquireIngestSlot("tok-a", 120)
	if ok {
		t.Fatal("request beyond burst should be rejected")
	}
	if retry < 1 {
		t.Fatalf("retryAfter should be >= 1s, got %d", retry)
	}
}

func TestAcquireIngestSlotPerTokenIsolation(t *testing.T) {
	ResetIngestLimiters()
	for i := 0; i < ingestBurst; i++ {
		acquireIngestSlot("tok-a", 120)
	}
	if _, ok := acquireIngestSlot("tok-a", 120); ok {
		t.Fatal("drained token should be rejected")
	}
	if _, ok := acquireIngestSlot("tok-b", 120); !ok {
		t.Fatal("other token should be independent and pass")
	}
}

func TestAcquireIngestSlotRateHotReload(t *testing.T) {
	ResetIngestLimiters()
	for i := 0; i < ingestBurst; i++ {
		acquireIngestSlot("tok-a", 1)
	}
	if _, ok := acquireIngestSlot("tok-a", 1); ok {
		t.Fatal("drained token should be rejected")
	}
	// 配置热更：同一 token 换速率后桶重建（满 burst），立即恢复放行
	if _, ok := acquireIngestSlot("tok-a", 120); !ok {
		t.Fatal("rebuilding limiter with new rate should refill the bucket")
	}
}

func TestAcquireIngestSlotMapBound(t *testing.T) {
	ResetIngestLimiters()
	// 填满桶表（模拟随机 token 洪水）
	for i := 0; i < ingestLimiterMaxEntries; i++ {
		if _, ok := acquireIngestSlot(floodToken(i), 120); !ok {
			t.Fatalf("fresh token %d should be admitted while table has room", i)
		}
	}
	// 表满后新 token 直接拒绝；已登记 token 不受影响
	if retry, ok := acquireIngestSlot("tok-new", 120); ok || retry != 60 {
		t.Fatalf("unregistered token under full table should be rejected with retryAfter=60, got ok=%v retry=%d", ok, retry)
	}
	if _, ok := acquireIngestSlot(floodToken(0), 120); !ok {
		t.Fatal("registered token should keep passing when table is full")
	}
}

func floodToken(i int) string {
	return "flood-" + strconv.Itoa(i)
}
