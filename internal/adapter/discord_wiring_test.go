package adapter

// Discord 适配器接线测试：webhook 回路 + payload builder 契约（text/embed/完整 JSON 透传）。
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

func TestDiscordWebhookSend(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(200)
	}))
	defer srv.Close()
	allowPrivateGuard(t)

	adp := NewDiscordAdapter()
	view := slackFakeView{cfg: channelcfg.ChannelConfig{WebhookUrl: srv.URL}}
	res, err := adp.Send(context.Background(), view, "hello discord", "")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("webhook send failed: status=%d err=%v", res.StatusCode, err)
	}
	var p map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &p) != nil || p["content"] != "hello discord" {
		t.Fatalf("payload 形态错误: %s", gotBody)
	}
}

func TestBuildDiscordPayload(t *testing.T) {
	// 完整 payload 透传（content 或 embeds 字段）
	p, err := buildDiscordPayload("", `{"embeds":[{"title":"t"}]}`)
	if err != nil || p["embeds"] == nil {
		t.Fatalf("embeds 透传失败: %v %v", p, err)
	}
	// embed 类型包装为 embeds 数组
	p, err = buildDiscordPayload("embed", `{"title":"t","description":"d"}`)
	if err != nil {
		t.Fatal(err)
	}
	arr, ok := p["embeds"].([]interface{})
	if !ok || len(arr) != 1 {
		t.Fatalf("embed 应包装成 embeds 数组: %v", p)
	}
	// 默认 text 包装
	p, err = buildDiscordPayload("", "plain")
	if err != nil || p["content"] != "plain" {
		t.Fatalf("默认 content 包装失败: %v %v", p, err)
	}
	// 坏 embed JSON 报错
	if _, err := buildDiscordPayload("embed", "{bad"); err == nil {
		t.Fatal("坏 embed JSON 应报错")
	}
}
