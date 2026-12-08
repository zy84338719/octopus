// Package weixinclaw 微信 ClawBot（iLink 智联协议）客户端与长轮询管理器。
//
// 协议要点（腾讯官方开放的个人号 Bot API，域名 ilinkai.weixin.qq.com）：
//   - 登录：GET get_bot_qrcode 出二维码 → 用户扫码 → GET get_qrcode_status
//     轮询到 {status:"confirmed", bot_token}，此后所有请求 Bearer bot_token
//   - 收消息：POST getupdates（35s 长轮询，get_updates_buf 游标必须持续更新）
//   - 发消息：POST sendmessage，必须携带收到的 context_token（对话关联核心）
//
// 凭证：bot_token 属敏感凭证；getupdates 游标与 context_token 存内存
// （重启后游标丢失会重放近期消息，业务侧按内容幂等即可）。
package weixinclaw

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"github.com/zy84338719/octopus/pkg/botrun"
	"time"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/concurrency/poll"
	"github.com/oekit/concurrency/retry"
	"github.com/oekit/logx"
	"github.com/oekit/pkg/httpjson"
	"github.com/zy84338719/octopus/pkg"
)

var log = logx.NewSlogLogger("octopus")

const DefaultBaseURL = "https://ilinkai.weixin.qq.com"

// Client 单个 ClawBot 账号的 API 客户端
type Client struct {
	BaseURL  string // 默认 https://ilinkai.weixin.qq.com
	BotToken string
	HTTP     *http.Client // nil 时用内置 client（出站走 urlguard 拨号防护）
}

// NewClient 创建客户端；botToken 为空时仅可调用 GetQRCode/QRCodeStatus（登录前）。
func NewClient(botToken string) *Client {
	return &Client{
		BaseURL:  DefaultBaseURL,
		BotToken: botToken,
		HTTP:     pkg.SafeHTTPClient(45 * time.Second), // getupdates 长轮询 hold 35s
	}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body interface{}) ([]byte, error) {
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = b
	}
	u := c.BaseURL + path
	if query != nil {
		u += "?" + query.Encode()
	}
	// iLink 固定请求头：X-WECHAT-UIN 为随机 uint32 十进制再 base64（防重放——
	// 随机源必须不可预测，math/rand 可观测推断，改走 crypto/rand）
	var rnd [4]byte
	_, _ = crand.Read(rnd[:])
	uin := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%d", binary.BigEndian.Uint32(rnd[:]))))
	raw, err := httpjson.DoRaw(ctx, c.HTTP, httpjson.Request{
		Method: method,
		URL:    u,
		Body:   payload,
		Header: func(h http.Header) {
			h.Set("Content-Type", "application/json")
			h.Set("AuthorizationType", "ilink_bot_token")
			h.Set("X-WECHAT-UIN", uin)
			if c.BotToken != "" {
				h.Set("Authorization", "Bearer "+c.BotToken)
			}
		},
	}, 1<<20)
	if err != nil {
		return nil, err
	}
	return raw.Body, nil
}

// ---- 登录 ----

type QRCodeResult struct {
	QRCode string `json:"qrcode"`
	URL    string `json:"url"`
}

// GetQRCode 获取登录二维码（bot_type=3 个人号）
func (c *Client) GetQRCode(ctx context.Context) (*QRCodeResult, error) {
	body, err := c.do(ctx, http.MethodGet, "/ilink/bot/get_bot_qrcode", url.Values{"bot_type": []string{"3"}}, nil)
	if err != nil {
		return nil, err
	}
	var out QRCodeResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse qrcode response: %w", err)
	}
	return &out, nil
}

type QRCodeStatus struct {
	Status   string `json:"status"` // waiting / scanned / confirmed / expired
	BotToken string `json:"bot_token"`
	BaseURL  string `json:"baseurl"`
	QRCode   string `json:"qrcode"`
}

// QRCodeStatus 轮询扫码状态；confirmed 时返回 bot_token（调用方必须持久化）
func (c *Client) QRCodeStatus(ctx context.Context, qrcode string) (*QRCodeStatus, error) {
	body, err := c.do(ctx, http.MethodGet, "/ilink/bot/get_qrcode_status", url.Values{"qrcode": []string{qrcode}}, nil)
	if err != nil {
		return nil, err
	}
	var out QRCodeStatus
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse qrcode status response: %w", err)
	}
	return &out, nil
}

// ---- 收消息 ----

// Message 收到的微信消息（节选核心字段）
type Message struct {
	FromUserID   string `json:"from_user_id"`
	ToUserID     string `json:"to_user_id"`
	MessageType  int    `json:"message_type"`
	ContextToken string `json:"context_token"`
	ItemList     []struct {
		Type     int `json:"type"`
		TextItem struct {
			Text string `json:"text"`
		} `json:"text_item"`
	} `json:"item_list"`
}

// Text 提取消息文本（type=1 文本项）
func (m *Message) Text() string {
	for _, it := range m.ItemList {
		if it.Type == 1 {
			return it.TextItem.Text
		}
	}
	return ""
}

type updatesResult struct {
	Ret           int        `json:"ret"`
	Msgs          []*Message `json:"msgs"`
	GetUpdatesBuf string     `json:"get_updates_buf"`
}

// GetUpdates 长轮询收消息（服务端 hold 最多 35s；cursor 必须持续更新）
func (c *Client) GetUpdates(ctx context.Context, cursor string) (*updatesResult, error) {
	body, err := c.do(ctx, http.MethodPost, "/ilink/bot/getupdates", nil, map[string]interface{}{
		"get_updates_buf": cursor,
		"base_info":       map[string]string{"channel_version": "1.0.2"},
	})
	if err != nil {
		return nil, err
	}
	var out updatesResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse getupdates response: %w", err)
	}
	if out.Ret != 0 {
		return nil, fmt.Errorf("getupdates ret=%d", out.Ret)
	}
	return &out, nil
}

// ---- 发消息 ----

// SendMessage 发送文本消息；contextToken 必须来自该联系人此前的一条入站消息
func (c *Client) SendMessage(ctx context.Context, toUserID, contextToken, text string) error {
	payload := map[string]interface{}{
		"msg": map[string]interface{}{
			"to_user_id":    toUserID,
			"message_type":  2,
			"message_state": 2,
			"context_token": contextToken,
			"item_list": []map[string]interface{}{
				{"type": 1, "text_item": map[string]string{"text": text}},
			},
		},
	}
	body, err := c.do(ctx, http.MethodPost, "/ilink/bot/sendmessage", nil, payload)
	if err != nil {
		return err
	}
	var out struct {
		Ret int    `json:"ret"`
		Msg string `json:"msg"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("parse sendmessage response: %w", err)
	}
	if out.Ret != 0 {
		return fmt.Errorf("sendmessage ret=%d msg=%s", out.Ret, out.Msg)
	}
	return nil
}

// ---- 长轮询管理器 ----

// Manager 管理全部 weixin_claw 通道的收消息循环；context_token 按联系人维护
type Manager struct {
	mu        sync.RWMutex
	runner    *botrun.Runner[ChannelSpec]
	ctxTokens map[string]string // from_user_id → 最近 context_token
	cursor    map[uint]string   // channelID → getupdates 游标

	// LoadChannels 拉取当前启用的 weixin_claw 通道（由上层注入）
	LoadChannels func(ctx context.Context) ([]ChannelSpec, error)
	// CursorStore getupdates 游标持久化（可选；注入 Redis 实现可避免重启后重放近期消息）
	CursorStore interface {
		Load(channelID uint) (string, bool)
		Save(channelID uint, cursor string)
	}
	// Callbacks 自动回复渲染（SetReplyRenderer 经提升暴露，锁内快照见 botrun）
	botrun.Callbacks
	// OnInboundMessage 入站消息回调（记录/审计等），可为 nil
	OnInboundMessage func(ctx context.Context, channelID uint, msg *Message)
}

// ChannelSpec 一个待运行通道的规格
type ChannelSpec struct {
	ID              uint
	BotToken        string
	ReplyTemplateID uint // 入站消息自动回复模板（0=不自动回复）
}

// DefaultManager 全局管理器（svc 启动时注入依赖并周期 Reconcile）
var DefaultManager = NewManager()

func NewManager() *Manager {
	m := &Manager{
		ctxTokens: map[string]string{},
		cursor:    map[uint]string{},
	}
	m.runner = &botrun.Runner[ChannelSpec]{
		Name:  "weixinclaw",
		IDOf:  func(sp ChannelSpec) uint { return sp.ID },
		Valid: func(sp ChannelSpec) bool { return sp.BotToken != "" }, // 未完成扫码绑定的通道不跑循环
		Load: func(ctx context.Context) ([]ChannelSpec, error) {
			if m.LoadChannels == nil {
				return nil, nil
			}
			return m.LoadChannels(ctx)
		},
		Start: m.runLoop,
		Stop:  m.dropCursor,
	}
	return m
}

// dropCursor 通道循环停止后清理其游标
func (m *Manager) dropCursor(channelID uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.cursor, channelID)
}

// Reconcile 让运行中的循环与"启用的 weixin_claw 通道集合"对齐（幂等，可周期调用）。
// 通道规格变化（换 BotToken/回复模板）会触发轮询重启。
func (m *Manager) Reconcile(ctx context.Context) {
	m.runner.Reconcile(ctx)
}

func (m *Manager) runLoop(ctx context.Context, sp ChannelSpec) {
	channelID := sp.ID
	client := NewClient(sp.BotToken)
	log.CtxInfof(ctx, "[weixinclaw] getupdates loop start: channelId=%d", channelID)

	// 循环骨架收编 poll.RunCursor（concurrency#144 落地，v0.31.0）：出错指数退避
	// + jitter、ctx 取消排水、批内单项 panic 收编单源库侧——本地 pkg/cursorpoll 退役。
	// 游标语义留在本包：按批保存服务端下发的最新游标（空游标不覆盖）
	_, _ = poll.RunCursor(ctx, poll.Config{
		ErrorBackoff: retry.Config{
			Delay:       3 * time.Second,
			Exponential: true,
			MaxDelay:    30 * time.Second,
			Jitter:      time.Second,
		},
	}, "",
		func(c context.Context, _ string) ([]*Message, string, error) {
			up, err := client.GetUpdates(c, m.nextCursor(channelID))
			if err != nil {
				return nil, "", err
			}
			m.saveCursor(channelID, up.GetUpdatesBuf)
			return up.Msgs, up.GetUpdatesBuf, nil
		},
		func(c context.Context, msg *Message) error {
			m.handleMessage(c, client, sp, msg)
			return nil
		})
}

// nextCursor 读取当前游标；为空时尝试从持久化存储恢复
func (m *Manager) nextCursor(channelID uint) string {
	m.mu.RLock()
	cursor := m.cursor[channelID]
	m.mu.RUnlock()
	if cursor == "" && m.CursorStore != nil {
		if saved, ok := m.CursorStore.Load(channelID); ok {
			m.mu.Lock()
			m.cursor[channelID] = saved
			m.mu.Unlock()
			return saved
		}
	}
	return cursor
}

// saveCursor 记录服务端下发的最新游标并持久化（空游标不覆盖）
func (m *Manager) saveCursor(channelID uint, cursor string) {
	if cursor == "" {
		return
	}
	m.mu.Lock()
	m.cursor[channelID] = cursor
	m.mu.Unlock()
	if m.CursorStore != nil {
		m.CursorStore.Save(channelID, cursor)
	}
}

// handleMessage 单条消息：记录 context_token（回复必须携带）→ 入站回调 → 自动回复模板
func (m *Manager) handleMessage(ctx context.Context, client *Client, sp ChannelSpec, msg *Message) {
	if msg.ContextToken != "" {
		m.mu.Lock()
		m.ctxTokens[msg.FromUserID] = msg.ContextToken
		m.mu.Unlock()
	}
	if m.OnInboundMessage != nil {
		m.OnInboundMessage(ctx, sp.ID, msg)
	}
	// 自动回复：配置了回复模板且收到文本消息（iLink 要求回复携带该消息的 context_token）
	if renderReply := m.Renderer(); sp.ReplyTemplateID > 0 && msg.Text() != "" && renderReply != nil {
		async.GoSafe(func() { m.sendAutoReply(client, sp, msg, renderReply) })
	}
}

// sendAutoReply 渲染回复模板并发送（后台执行；renderReply 为锁内快照）
func (m *Manager) sendAutoReply(client *Client, sp ChannelSpec, msg *Message, renderReply botrun.ReplyRenderer) {
	bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	reply, err := renderReply(sp.ReplyTemplateID, map[string]string{
		"from":    msg.FromUserID,
		"to":      msg.ToUserID,
		"content": msg.Text(),
		"time":    time.Now().Format("2006-01-02 15:04:05"),
	})
	if err != nil {
		log.CtxErrorf(bgCtx, "[weixinclaw] render reply failed: %v", err)
		return
	}
	if err := client.SendMessage(bgCtx, msg.FromUserID, msg.ContextToken, reply); err != nil {
		log.CtxErrorf(bgCtx, "[weixinclaw] auto reply failed: from=%s err=%v", msg.FromUserID, err)
	}
}

// SendTo 通过通道指定联系人发送文本（ctxToken 来自该联系人最近的入站消息）
func (m *Manager) SendTo(ctx context.Context, botToken, toUserID, text string) error {
	m.mu.RLock()
	ctxToken := m.ctxTokens[toUserID]
	m.mu.RUnlock()
	if ctxToken == "" {
		return fmt.Errorf("no context_token for %s: 需对方先发来一条消息（iLink 协议要求回复携带对话上下文）", toUserID)
	}
	client := NewClient(botToken)
	return client.SendMessage(ctx, toUserID, ctxToken, text)
}
