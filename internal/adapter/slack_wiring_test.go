package adapter

// Slack 适配器 Send 接线测试：httptest 回路锁 HTTP 形态——
// webhook/bot 双模式的 payload、Authorization 头、ok=false 错误映射。
// 纯 builder 已有测试；本文件锁「适配器到 HTTP 的接线」。
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oekit/pkg/urlguard"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// allowPrivateGuard 测试期间放行 loopback（httptest 目标），结束自动还原
func allowPrivateGuard(t *testing.T) {
	t.Helper()
	g, err := urlguard.New(urlguard.WithAllowPrivate())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(infra.SetOutboundGuardForTest(g))
}

type slackFakeView struct{ cfg channelcfg.ChannelConfig }

func (v slackFakeView) ParseConfig() (*channelcfg.ChannelConfig, error) {
	c := v.cfg
	return &c, nil
}

func TestSlackWebhookSend(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	allowPrivateGuard(t)
	adp := NewSlackAdapter()
	view := slackFakeView{cfg: channelcfg.ChannelConfig{WebhookUrl: srv.URL}}
	res, err := adp.Send(context.Background(), view, "hello slack", "")
	if err != nil {
		t.Fatalf("webhook send failed: %v", err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("status=%d", res.StatusCode)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["text"] != "hello slack" {
		t.Fatalf("payload 形态错误: %s", gotBody)
	}
}

func TestSlackBotMode(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotAuth = r.Header.Get("Authorization")
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
	}))
	defer srv.Close()
	adp := NewSlackAdapter()
	view := slackFakeView{cfg: channelcfg.ChannelConfig{BotToken: "xoxb-test", Channel: "C123"}}
	defer func(orig string) { slackChatPostURL = orig }(slackChatPostURL)
	slackChatPostURL = srv.URL
	allowPrivateGuard(t)
	_, err := adp.Send(context.Background(), view, "hi", "")
	if err == nil || !strings.Contains(err.Error(), "channel_not_found") {
		t.Fatalf("ok=false 应映射为错误: %v", err)
	}
	if gotAuth != "Bearer xoxb-test" {
		t.Fatalf("Authorization 头不符: %q", gotAuth)
	}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &payload) != nil || payload["channel"] != "C123" {
		t.Fatalf("channel 未注入 payload: %s", gotBody)
	}
}
