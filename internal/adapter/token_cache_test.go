package adapter

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oekit/pkg/cache"
)

// resetTokenCache 测试隔离：换新缓存实例，避免用例间串状态。
func resetTokenCache() {
	globalTokenCache = cache.NewSingleFlightCache[string](cache.NewLocalCache[string](cache.LocalConfig[string]{
		TTL:     tokenCacheTTL,
		MaxSize: tokenCacheMaxSize,
	}))
}

func TestGetOrFetchToken_MissThenHit(t *testing.T) {
	resetTokenCache()
	ctx := context.Background()
	var calls int32
	fetch := func(ctx context.Context) (string, error) {
		atomic.AddInt32(&calls, 1)
		return "tok-1", nil
	}

	tok, err := getOrFetchToken(ctx, "k1", time.Minute, fetch)
	if err != nil || tok != "tok-1" {
		t.Fatalf("first fetch = %q, %v; want tok-1, nil", tok, err)
	}
	tok, err = getOrFetchToken(ctx, "k1", time.Minute, fetch)
	if err != nil || tok != "tok-1" {
		t.Fatalf("second fetch = %q, %v; want tok-1, nil", tok, err)
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("fetch called %d times; want 1 (second call must hit cache)", n)
	}
}

func TestGetOrFetchToken_FetchErrorNotCached(t *testing.T) {
	resetTokenCache()
	ctx := context.Background()
	boom := errors.New("upstream down")
	var calls int32
	fetch := func(ctx context.Context) (string, error) {
		atomic.AddInt32(&calls, 1)
		if atomic.LoadInt32(&calls) == 1 {
			return "", boom
		}
		return "tok-2", nil
	}

	if _, err := getOrFetchToken(ctx, "k2", time.Minute, fetch); !errors.Is(err, boom) {
		t.Fatalf("first call err = %v; want %v", err, boom)
	}
	tok, err := getOrFetchToken(ctx, "k2", time.Minute, fetch)
	if err != nil || tok != "tok-2" {
		t.Fatalf("retry after failure = %q, %v; want tok-2, nil (failure must not be cached)", tok, err)
	}
}

func TestGetOrFetchToken_SingleflightDedup(t *testing.T) {
	resetTokenCache()
	ctx := context.Background()
	var calls int32
	release := make(chan struct{})
	fetch := func(ctx context.Context) (string, error) {
		atomic.AddInt32(&calls, 1)
		<-release // 压住回源，让并发窗口足够宽
		return "tok-3", nil
	}

	const n = 16
	var wg sync.WaitGroup
	toks := make([]string, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			toks[i], errs[i] = getOrFetchToken(ctx, "k3", time.Minute, fetch)
		}(i)
	}
	time.Sleep(50 * time.Millisecond) // 等全部 goroutine 进入
	close(release)
	wg.Wait()

	for i := 0; i < n; i++ {
		if errs[i] != nil || toks[i] != "tok-3" {
			t.Fatalf("goroutine %d = %q, %v; want tok-3, nil", i, toks[i], errs[i])
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("fetch called %d times; want 1 (singleflight must dedup)", got)
	}
}

func TestGetOrFetchToken_DynamicTTLExpiry(t *testing.T) {
	resetTokenCache()
	ctx := context.Background()
	var calls int32
	fetch := func(ctx context.Context) (string, error) {
		atomic.AddInt32(&calls, 1)
		return fmt.Sprintf("tok-%d", atomic.LoadInt32(&calls)), nil
	}

	if tok, err := getOrFetchToken(ctx, "k4", 60*time.Millisecond, fetch); err != nil || tok != "tok-1" {
		t.Fatalf("first = %q, %v; want tok-1", tok, err)
	}
	if tok, _ := getOrFetchToken(ctx, "k4", 60*time.Millisecond, fetch); tok != "tok-1" {
		t.Fatalf("within ttl = %q; want tok-1 (cache hit)", tok)
	}
	time.Sleep(80 * time.Millisecond) // 等过期
	if tok, err := getOrFetchToken(ctx, "k4", 60*time.Millisecond, fetch); err != nil || tok != "tok-2" {
		t.Fatalf("after ttl = %q, %v; want tok-2 (expired → refetch)", tok, err)
	}
}
