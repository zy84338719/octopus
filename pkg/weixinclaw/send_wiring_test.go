package weixinclaw

// Send 接线测试：httptest 回路锁 iLink sendmessage 契约——
// 载荷形态（to_user_id/message_type/context_token/item_list）与 ret!=0 错误映射。
import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientSendMessagePayload(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"ret":0,"msg":"ok"}`))
	}))
	defer srv.Close()

	c := NewClient("BT")
	c.BaseURL = srv.URL
	c.HTTP = &http.Client{}
	if err := c.SendMessage(context.Background(), "wxid_abc", "ctx-token-1", "hi"); err != nil {
		t.Fatalf("send failed: %v", err)
	}
	var p struct {
		Msg struct {
			ToUserID     string `json:"to_user_id"`
			MessageType  int    `json:"message_type"`
			ContextToken string `json:"context_token"`
			Items        []struct {
				Type     int `json:"type"`
				TextItem struct {
					Text string `json:"text"`
				} `json:"text_item"`
			} `json:"item_list"`
		} `json:"msg"`
	}
	if json.Unmarshal([]byte(gotBody), &p) != nil {
		t.Fatalf("payload 非法: %s", gotBody)
	}
	if p.Msg.ToUserID != "wxid_abc" || p.Msg.MessageType != 2 || p.Msg.ContextToken != "ctx-token-1" {
		t.Fatalf("iLink 载荷字段不符: %+v", p.Msg)
	}
	if len(p.Msg.Items) != 1 || p.Msg.Items[0].TextItem.Text != "hi" {
		t.Fatalf("item_list 形态不符: %+v", p.Msg.Items)
	}
}

func TestSendToRequiresContextToken(t *testing.T) {
	m := &Manager{ctxTokens: map[string]string{}}
	err := m.SendTo(context.Background(), "BT", "wxid_nobody", "hi")
	if err == nil || !strings.Contains(err.Error(), "no context_token") {
		t.Fatalf("无上下文应报协议要求错误: %v", err)
	}
}
