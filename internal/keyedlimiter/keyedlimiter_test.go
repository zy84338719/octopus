package keyedlimiter

import (
	"testing"
)

// 薄适配层锁定 octopus 消费语义；桶/护栏/回收/探测本体由
// oekit/concurrency/ratelimit KeyedLimiterOf 的库侧契约测试覆盖。

func newRegistry(t *testing.T) *Registry[string] {
	t.Helper()
	r := New[string](2, 60)
	r.Reset()
	return r
}

func TestAllowBurstThenRetryAfter(t *testing.T) {
	r := newRegistry(t)
	for i := 0; i < 2; i++ {
		if retry, ok := r.AllowWithRetryAfter("k", 120); !ok {
			t.Fatalf("burst token %d should be allowed", i)
		} else if retry != 0 {
			t.Fatalf("allowed call should report retryAfter=0, got %d", retry)
		}
	}
	retry, ok := r.AllowWithRetryAfter("k", 120)
	if ok {
		t.Fatal("should be rejected after burst exhausted")
	}
	if retry < 1 {
		t.Fatalf("retryAfter should be >= 1, got %d", retry)
	}
}

func TestDefaultPerMin(t *testing.T) {
	r := New[string](10, 60)
	// perMin<=0 走 defaultPerMin=60：60/分钟 ≈ 1/s，burst 10 内连发 10 条应全放行
	for i := 0; i < 10; i++ {
		if _, ok := r.AllowWithRetryAfter("k", 0); !ok {
			t.Fatalf("token %d should be allowed under default rate", i)
		}
	}
}

func TestRateHotReloadRebuild(t *testing.T) {
	r := newRegistry(t)
	// 1/分钟 的桶迅速耗尽
	for i := 0; i < 2; i++ {
		r.AllowWithRetryAfter("k", 1)
	}
	if _, ok := r.AllowWithRetryAfter("k", 1); ok {
		t.Fatal("should be exhausted at 1/min")
	}
	// 速率热更到 120/分钟：Replace 换桶后立即可用
	if _, ok := r.AllowWithRetryAfter("k", 120); !ok {
		t.Fatal("rebuild on rate change should allow immediately")
	}
}

func TestMaxEntriesCap(t *testing.T) {
	// burst 5：每个 key 填充时只消耗 1 个 token，留余量给「已登记 key 不受表满影响」断言
	r := New[string](5, 120, WithMaxEntries(3, 60))
	for _, k := range []string{"a", "b", "c"} {
		if _, ok := r.AllowWithRetryAfter(k, 120); !ok {
			t.Fatalf("key %s should be allowed while under cap", k)
		}
	}
	// 表满：新 key 拒绝且 Retry-After=60，已登记 key 不受影响
	if retry, ok := r.AllowWithRetryAfter("d", 120); ok || retry != 60 {
		t.Fatalf("full table should reject new key with retry=60, got ok=%v retry=%d", ok, retry)
	}
	if _, ok := r.AllowWithRetryAfter("a", 120); !ok {
		t.Fatal("registered key should be unaffected by cap")
	}
}

func TestResetAndLen(t *testing.T) {
	r := newRegistry(t)
	r.Allow("k", 120)
	if r.Len() != 1 {
		t.Fatalf("Len should be 1, got %d", r.Len())
	}
	r.Reset()
	if r.Len() != 0 {
		t.Fatalf("Len after reset should be 0, got %d", r.Len())
	}
	// Reset 后重建的注册表可继续正常工作
	if _, ok := r.AllowWithRetryAfter("k2", 120); !ok {
		t.Fatal("registry should work after reset")
	}
}
