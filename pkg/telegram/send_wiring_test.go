package telegram

// Send 接线测试：httptest 回路锁 sendMessage 契约——payload 形态、
// parse_mode 透传、ok=false 错误映射（收消息循环已有测试，本文件锁发送侧）。
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientSendMessage(t *testing.T) {
	var gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath = r.URL.Path
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":7}}`))
	}))
	defer srv.Close()

	c := NewClient("TOK123")
	c.BaseURL = srv.URL
	c.HTTP = plainHTTP()
	msg, err := c.SendMessage(context.Background(), 42, "hello", "HTML")
	if err != nil || msg == nil || msg.MessageID != 7 {
		t.Fatalf("send failed: msg=%v err=%v", msg, err)
	}
	if gotPath != "/botTOK123/sendMessage" {
		t.Fatalf("路径不符: %s", gotPath)
	}
	var p map[string]interface{}
	if json.Unmarshal([]byte(gotBody), &p) != nil {
		t.Fatalf("payload 非法: %s", gotBody)
	}
	if p["chat_id"] != float64(42) || p["text"] != "hello" || p["parse_mode"] != "HTML" {
		t.Fatalf("payload 字段不符: %v", p)
	}
}

func TestClientSendMessageErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
	}))
	defer srv.Close()

	c := NewClient("T")
	c.BaseURL = srv.URL
	c.HTTP = plainHTTP()
	_, err := c.SendMessage(context.Background(), 1, "x", "")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("ok=false 应带 description 报错: %v", err)
	}
}

// plainHTTP 裸客户端：绕开 NewClient 默认挂的 SSRF 拨号（httptest loopback 目标专用）
func plainHTTP() *http.Client { return &http.Client{} }
