package adapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// TestOpenClawSendRetryAfter OpenClaw 出站经 httpjson.DoRaw：429 响应头
// Retry-After 必须透出（engine 退避采纳），业务错误体照常映射。
func TestOpenClawSendRetryAfter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "90")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"ok":false,"error":"rate limited"}`))
	}))
	defer srv.Close()

	view := slackFakeView{cfg: channelcfg.ChannelConfig{
		GatewayUrl: srv.URL,
		HookToken:  "test-token",
	}}
	res, err := NewOpenClawAdapter().Send(context.Background(), view, "hi", "")
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("expected hook error, got %v", err)
	}
	if res == nil || res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.RetryAfter != 90*time.Second {
		t.Fatalf("Retry-After not propagated: %v", res.RetryAfter)
	}
}
