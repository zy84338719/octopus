package middleware

// panic_accesslog_test.go —— 钉住 middleware#20 修复对 octopus 栈（DefaultMiddleware
// 标准栈）的受益面：handler panic 的请求同样产出访问记录（Panic=true、Status=500），
// 不再是最需观测的请求零记录。修复在 oekit middleware v0.12.0 的 chainmw.AccessLog
// 内核（panic 恢复点产出 AccessRecord 后按原值重抛），本测试经 sink 捕获实证。

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	mw "github.com/oekit/middleware"
	"github.com/stretchr/testify/require"
)

type accessRecSink struct {
	mu   sync.Mutex
	recs []mw.AccessRecord
}

func (s *accessRecSink) add(_ context.Context, _ *app.RequestContext, rec mw.AccessRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = append(s.recs, rec)
	return nil
}

func (s *accessRecSink) all() []mw.AccessRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mw.AccessRecord{}, s.recs...)
}

// TestPanicRequestStillProducesAccessRecord 回归：panic 请求必有访问记录（#20）。
func TestPanicRequestStillProducesAccessRecord(t *testing.T) {
	sink := &accessRecSink{}
	h := server.Default(server.WithHostPorts("127.0.0.1:0"))
	stack := mw.DefaultMiddleware(mw.StackConfig{
		SkipPaths: []string{"/metrics", "/ping"},
		AccessLogOptions: []mw.AccessLogOption{
			mw.WithAccessLogSink(sink.add),
		},
	})
	for _, m := range stack {
		h.Use(m)
	}
	h.GET("/boom", func(ctx context.Context, c *app.RequestContext) {
		panic("intentional boom")
	})
	h.GET("/ok", func(ctx context.Context, c *app.RequestContext) {
		c.String(http.StatusOK, "fine")
	})

	// panic 请求：Recovery 兜底 500，AccessLog 内核在 panic 恢复点先留痕
	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/boom", &ut.Body{})
	require.Equal(t, http.StatusInternalServerError, resp.Code)
	// 正常请求：对照组，Panic=false
	resp = ut.PerformRequest(h.Engine, http.MethodGet, "/ok", &ut.Body{})
	require.Equal(t, http.StatusOK, resp.Code)

	recs := sink.all()
	var boom, ok bool
	for _, r := range recs {
		switch r.Path {
		case "/boom":
			boom = true
			require.True(t, r.Panic, "panic 请求的访问记录必须带 Panic 标记（middleware#20）")
			require.Equal(t, http.StatusInternalServerError, r.Status)
		case "/ok":
			ok = true
			require.False(t, r.Panic, "正常请求不应带 Panic 标记")
		}
	}
	require.True(t, boom, "panic 请求必须产出访问记录（最需要观测的请求不能零记录）")
	require.True(t, ok, "正常请求也必须产出访问记录")
}
