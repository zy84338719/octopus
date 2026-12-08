package weixinclaw

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// memCursorStore 内存游标持久化假件
type memCursorStore struct {
	mu    sync.Mutex
	saved map[uint]string
}

func newMemCursorStore() *memCursorStore { return &memCursorStore{saved: map[uint]string{}} }

func (s *memCursorStore) Load(channelID uint) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.saved[channelID]
	return v, ok
}

func (s *memCursorStore) Save(channelID uint, cursor string) {
	s.mu.Lock()
	s.saved[channelID] = cursor
	s.mu.Unlock()
}

func TestNextCursorRestore(t *testing.T) {
	m := NewManager()
	store := newMemCursorStore()
	store.Save(3, "cur-42")
	m.CursorStore = store

	// 内存为空时从持久化恢复并回填缓存
	assert.Equal(t, "cur-42", m.nextCursor(3))
	assert.Equal(t, "cur-42", m.nextCursor(3))

	// 无持久化时返回空串
	assert.Equal(t, "", m.nextCursor(4))
}

func TestSaveCursorIgnoresEmpty(t *testing.T) {
	m := NewManager()
	store := newMemCursorStore()
	m.CursorStore = store

	m.saveCursor(1, "cur-a")
	m.saveCursor(1, "") // 服务端偶发空游标：不得覆盖，也不得触发持久化
	m.saveCursor(1, "cur-b")

	assert.Equal(t, "cur-b", m.nextCursor(1))
	got, ok := store.Load(1)
	assert.True(t, ok)
	assert.Equal(t, "cur-b", got)
}

// 无回复模板时消息只做 context_token 记录 + 入站回调，不触发渲染与发送
func TestHandleMessageRecordsContextToken(t *testing.T) {
	m := NewManager()
	var inbound []Message
	m.OnInboundMessage = func(ctx context.Context, channelID uint, msg *Message) {
		inbound = append(inbound, *msg)
	}

	sp := ChannelSpec{ID: 1, ReplyTemplateID: 0} // 0 = 不自动回复
	msg := &Message{FromUserID: "wxid_abc", ContextToken: "ctx-1", ItemList: []struct {
		Type     int `json:"type"`
		TextItem struct {
			Text string `json:"text"`
		} `json:"text_item"`
	}{{Type: 1, TextItem: struct {
		Text string `json:"text"`
	}{Text: "你好"}}}}

	m.handleMessage(context.Background(), nil, sp, msg)

	assert.Len(t, inbound, 1)
	m.mu.RLock()
	tok := m.ctxTokens["wxid_abc"]
	m.mu.RUnlock()
	assert.Equal(t, "ctx-1", tok, "context_token 必须按联系人记录（回复时携带）")
}
