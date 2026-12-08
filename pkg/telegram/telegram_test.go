package telegram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/oekit/pkg/urlguard"
)

// memOffsetStore 内存 offset 持久化假件
type memOffsetStore struct {
	mu    sync.Mutex
	saved map[uint]int64
	saves atomic.Int32
}

func newMemOffsetStore() *memOffsetStore { return &memOffsetStore{saved: map[uint]int64{}} }

func (s *memOffsetStore) Load(channelID uint) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.saved[channelID]
	return v, ok
}

func (s *memOffsetStore) Save(channelID uint, offset int64) {
	s.mu.Lock()
	s.saved[channelID] = offset
	s.mu.Unlock()
	s.saves.Add(1)
}

func TestAdvanceOffsetMonotonic(t *testing.T) {
	m := NewManager()
	store := newMemOffsetStore()
	m.OffsetStore = store

	// 正常推进：内存与持久化同步
	m.advanceOffset(1, 100)
	m.advanceOffset(1, 105)
	got, ok := store.Load(1)
	assert.True(t, ok)
	assert.Equal(t, int64(105), got)
	assert.Equal(t, int64(105), m.nextOffset(1))

	// 乱序旧 offset 不回退，但持久化仍记录（与原实现一致：Save 无条件调用）
	m.advanceOffset(1, 103)
	assert.Equal(t, int64(105), m.nextOffset(1))
	assert.Equal(t, int32(3), store.saves.Load())
}

func TestNextOffsetRestore(t *testing.T) {
	m := NewManager()
	store := newMemOffsetStore()
	store.Save(7, 42)
	m.OffsetStore = store

	// 内存为 0 时从持久化恢复并回填缓存
	assert.Equal(t, int64(42), m.nextOffset(7))
	assert.Equal(t, int64(42), m.nextOffset(7))

	// 无持久化时保持 0
	assert.Equal(t, int64(0), m.nextOffset(8))
}

// httptestTelegram 起本机假 Telegram API（长轮询 ctx 取消后进程不残留网络调用）
func httptestTelegram(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// localClient 构造指向本机 httptest 目标的客户端：httptest 固定监听 127.0.0.1
// （loopback，出站 SSRF 缺省阻断），测试需显式放行内网。
func localClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	g, err := urlguard.New(urlguard.WithAllowPrivate())
	assert.Nil(t, err)
	c := NewClient("tok")
	c.BaseURL = baseURL
	c.HTTP = &http.Client{
		Timeout:   65 * time.Second,
		Transport: &http.Transport{DialContext: g.DialFunc(nil)},
	}
	return c
}

func TestHandleMessageCommandPriority(t *testing.T) {
	srv := httptestTelegram(t)
	m := NewManager()
	client := localClient(t, srv.URL)

	var inbound atomic.Int32
	var renders atomic.Int32
	m.OnInboundMessage = func(ctx context.Context, channelID uint, msg *Message) { inbound.Add(1) }
	m.SetReplyRenderer(func(templateId uint, vars map[string]string) (string, error) {
		renders.Add(1)
		return "自动回复", nil
	})
	m.SetCommandHandler(func(channelID uint, from, chatID, text string) (bool, string) {
		return true, "" // 命中指令且回执为空：不应触发任何发送
	})

	sp := ChannelSpec{ID: 1, ReplyTemplateID: 9}
	msg := &Message{MessageID: 1, Chat: &Chat{ID: -100}, Text: "ok 3"}

	m.handleMessage(context.Background(), client, sp, msg)

	assert.Equal(t, int32(1), inbound.Load(), "入站回调应收到消息")
	assert.Equal(t, int32(0), renders.Load(), "指令命中后不应走自动回复模板")
}

func TestReplyVarsAssembly(t *testing.T) {
	msg := &Message{
		MessageID: 11,
		From:      &User{ID: 5, FirstName: "San", LastName: "Zhang", Username: "sam"},
		Chat:      &Chat{ID: -100, Title: "值班群", Type: "group"},
		Text:      "ok 3",
	}
	vars := replyVars(msg)

	assert.Equal(t, "-100", vars["chat_id"])
	assert.Equal(t, "11", vars["message_id"])
	assert.Equal(t, "ok 3", vars["text"])
	assert.Equal(t, "5", vars["from_id"])
	assert.Equal(t, "San Zhang", vars["from_name"])
	assert.Equal(t, "sam", vars["from_username"])
	assert.Equal(t, "值班群", vars["chat_title"])
	assert.Equal(t, "group", vars["chat_type"])
	assert.NotEmpty(t, vars["time"])
}
