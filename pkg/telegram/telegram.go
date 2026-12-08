// Package telegram Telegram Bot API 客户端与长轮询管理器。
//
// API 要点：
//   - 认证：Bot Token（从 @BotFather 获取），所有请求 URL 前缀 /bot{token}/
//   - 收消息：GET getUpdates（长轮询，offset 游标递增）
//   - 发消息：POST sendMessage（需 chat_id + text）
//   - parse_mode：HTML / MarkdownV2
package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/zy84338719/octopus/pkg/botrun"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/concurrency/poll"
	"github.com/oekit/concurrency/retry"
	"github.com/oekit/logx"
	"github.com/oekit/pkg/httpjson"
	"github.com/zy84338719/octopus/pkg"
)

var log = logx.NewSlogLogger("octopus")

const DefaultBaseURL = "https://api.telegram.org"

// Client 单个 Telegram Bot 的 API 客户端
type Client struct {
	BaseURL  string // 默认 https://api.telegram.org
	BotToken string
	HTTP     *http.Client
}

// NewClient 创建客户端
func NewClient(botToken string) *Client {
	return &Client{
		BaseURL:  DefaultBaseURL,
		BotToken: botToken,
		HTTP:     pkg.SafeHTTPClient(65 * time.Second), // getUpdates 长轮询 hold 最多 60s
	}
}

func (c *Client) do(ctx context.Context, method, apiMethod string, params map[string]interface{}) ([]byte, error) {
	var payload []byte
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		payload = b
	}

	u := fmt.Sprintf("%s/bot%s/%s", c.BaseURL, c.BotToken, apiMethod)
	raw, err := httpjson.DoRaw(ctx, c.HTTP, httpjson.Request{
		Method: method,
		URL:    u,
		Body:   payload,
		Header: func(h http.Header) {
			if params != nil {
				h.Set("Content-Type", "application/json")
			}
		},
	}, 1<<20)
	if err != nil {
		return nil, err
	}
	return raw.Body, nil
}

// ---- 收消息 ----

// Update Telegram 更新对象（核心字段）
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message,omitempty"`
}

// Message Telegram 消息对象（核心字段）
type Message struct {
	MessageID int64  `json:"message_id"`
	From      *User  `json:"from,omitempty"`
	Chat      *Chat  `json:"chat"`
	Text      string `json:"text,omitempty"`
	Date      int64  `json:"date"`
}

// User Telegram 用户
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
}

// Chat Telegram 聊天
type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"` // private/group/supergroup/channel
	Title string `json:"title,omitempty"`
}

type getUpdatesResult struct {
	OK     bool      `json:"ok"`
	Result []*Update `json:"result"`
}

// GetUpdates 长轮询收消息（timeout 秒，offset 为已处理最大 update_id+1）
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeout int) ([]*Update, error) {
	params := map[string]interface{}{
		"timeout": timeout,
	}
	if offset > 0 {
		params["offset"] = offset
	}

	body, err := c.do(ctx, http.MethodGet, "getUpdates", params)
	if err != nil {
		return nil, err
	}
	var out getUpdatesResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse getUpdates response: %w", err)
	}
	if !out.OK {
		return nil, fmt.Errorf("getUpdates failed: %s", string(body))
	}
	return out.Result, nil
}

// ---- 发消息 ----

type sendMessageResult struct {
	OK          bool     `json:"ok"`
	Result      *Message `json:"result,omitempty"`
	Description string   `json:"description,omitempty"`
}

// SendMessage 发送文本消息
func (c *Client) SendMessage(ctx context.Context, chatID int64, text, parseMode string) (*Message, error) {
	params := map[string]interface{}{
		"chat_id": chatID,
		"text":    text,
	}
	if parseMode != "" {
		params["parse_mode"] = parseMode
	}

	body, err := c.do(ctx, http.MethodPost, "sendMessage", params)
	if err != nil {
		return nil, err
	}
	var out sendMessageResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse sendMessage response: %w", err)
	}
	if !out.OK {
		return nil, fmt.Errorf("sendMessage failed: %s", out.Description)
	}
	return out.Result, nil
}

// ---- 长轮询管理器 ----

// ChannelSpec 一个待运行通道的规格
type ChannelSpec struct {
	ID              uint
	BotToken        string
	ChatID          int64  // 默认目标聊天 ID（发送用）
	ParseMode       string // HTML / MarkdownV2
	ReplyTemplateID uint   // 入站消息自动回复模板（0=不自动回复）
	ReceiveEnabled  bool   // 是否启用接收
}

// Manager 管理全部 telegram 通道的收消息循环。
// 生命周期巡检（增删/规格变化重启）委托 botrun.Runner；本结构只保留轮询机制与 offset 管理。
type Manager struct {
	mu      sync.RWMutex
	runner  *botrun.Runner[ChannelSpec]
	offsets map[uint]int64 // channelID → getUpdates offset

	// LoadChannels 拉取当前启用的 telegram 通道（由上层注入）
	LoadChannels func(ctx context.Context) ([]ChannelSpec, error)
	// OffsetStore offset 持久化（可选；注入 Redis 实现可避免重启后重放）
	OffsetStore interface {
		Load(channelID uint) (int64, bool)
		Save(channelID uint, offset int64)
	}
	// Callbacks 自动回复渲染 + IM 指令处理（Set 方法经提升暴露，锁内快照见 botrun）
	botrun.Callbacks
	// OnInboundMessage 入站消息回调（记录/审计等），可为 nil
	OnInboundMessage func(ctx context.Context, channelID uint, msg *Message)
}

// CommandHandler IM 指令处理器（agent 会话确认等）：返回 handled=true 时以 reply 原文回复
type CommandHandler = botrun.CommandHandler

// DefaultManager 全局管理器（svc 启动时注入依赖并周期 Reconcile）
var DefaultManager = NewManager()

func NewManager() *Manager {
	m := &Manager{
		offsets: map[uint]int64{},
	}
	m.runner = &botrun.Runner[ChannelSpec]{
		Name:  "telegram",
		IDOf:  func(sp ChannelSpec) uint { return sp.ID },
		Valid: func(sp ChannelSpec) bool { return sp.ReceiveEnabled && sp.BotToken != "" },
		Load: func(ctx context.Context) ([]ChannelSpec, error) {
			if m.LoadChannels == nil {
				return nil, nil
			}
			return m.LoadChannels(ctx)
		},
		Start: m.runLoop,
		Stop:  m.dropOffset,
	}
	return m
}

// dropOffset 通道循环停止后清理其 offset
func (m *Manager) dropOffset(channelID uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.offsets, channelID)
}

// Manager 内嵌 botrun.Callbacks（SetReplyRenderer/SetCommandHandler 经提升暴露，锁内快照）

// Reconcile 让运行中的循环与"启用接收的 telegram 通道集合"对齐（幂等，可周期调用）。
// 通道规格变化（换 Token/回复模板/开关）会触发轮询重启。
func (m *Manager) Reconcile(ctx context.Context) {
	m.runner.Reconcile(ctx)
}

func (m *Manager) runLoop(ctx context.Context, sp ChannelSpec) {
	channelID := sp.ID
	client := NewClient(sp.BotToken)
	log.CtxInfof(ctx, "[telegram] getUpdates loop start: channelId=%d", channelID)

	// 循环骨架收编 poll.RunCursor（concurrency#144 落地，v0.31.0）：出错指数退避
	// + jitter、ctx 取消排水、批内单项 panic 收编单源库侧——本地 pkg/cursorpoll 退役。
	// 游标语义留在本包：offset 逐条推进（无消息的 update 也前进）并持久化
	_, _ = poll.RunCursor(ctx, poll.Config{
		ErrorBackoff: retry.Config{
			Delay:       3 * time.Second,
			Exponential: true,
			MaxDelay:    30 * time.Second,
			Jitter:      time.Second,
		},
	}, "0",
		func(c context.Context, cur string) ([]*Message, string, error) {
			off, err := strconv.ParseInt(cur, 10, 64)
			if err != nil {
				off = 0
			}
			updates, err := client.GetUpdates(c, m.nextOffset(channelID), 60)
			if err != nil {
				return nil, cur, err
			}
			msgs := make([]*Message, 0, len(updates))
			last := off
			for _, upd := range updates {
				m.advanceOffset(channelID, upd.UpdateID+1)
				last = upd.UpdateID + 1
				if upd.Message == nil || upd.Message.Text == "" {
					continue
				}
				msgs = append(msgs, upd.Message)
			}
			return msgs, strconv.FormatInt(last, 10), nil
		},
		func(c context.Context, msg *Message) error {
			m.handleMessage(c, client, sp, msg)
			return nil
		})
}

// nextOffset 读取当前游标；为 0 时尝试从持久化存储恢复
func (m *Manager) nextOffset(channelID uint) int64 {
	m.mu.RLock()
	offset := m.offsets[channelID]
	m.mu.RUnlock()
	if offset == 0 && m.OffsetStore != nil {
		if saved, ok := m.OffsetStore.Load(channelID); ok {
			m.mu.Lock()
			m.offsets[channelID] = saved
			m.mu.Unlock()
			return saved
		}
	}
	return offset
}

// advanceOffset 推进游标（只前进不回退）并持久化
func (m *Manager) advanceOffset(channelID uint, newOffset int64) {
	m.mu.Lock()
	if newOffset > m.offsets[channelID] {
		m.offsets[channelID] = newOffset
	}
	m.mu.Unlock()
	if m.OffsetStore != nil {
		m.OffsetStore.Save(channelID, newOffset)
	}
}

// handleMessage 单条消息分发：回调 → 指令优先（命中则后台回执指令结果）→ 自动回复模板
func (m *Manager) handleMessage(ctx context.Context, client *Client, sp ChannelSpec, msg *Message) {
	if m.OnInboundMessage != nil {
		m.OnInboundMessage(ctx, sp.ID, msg)
	}

	// 指令优先：命中 agent 会话指令（ok/deny/done）时回执指令结果，不走自动回复模板
	renderReply, commandHandler := m.Renderer(), m.Handler()
	if commandHandler != nil {
		if handled, reply := commandHandler(sp.ID, fromDisplayName(msg), strconv.FormatInt(msg.Chat.ID, 10), msg.Text); handled {
			if reply != "" {
				m.replyBackground(client, msg.Chat.ID, reply, "command")
			}
			return
		}
	}

	// 自动回复
	if sp.ReplyTemplateID > 0 && renderReply != nil {
		async.GoSafe(func() { m.sendAutoReply(client, sp, msg, renderReply) })
	}
}

// fromDisplayName 消息发送人展示名：Username 优先，回退 FirstName
func fromDisplayName(msg *Message) string {
	if msg.From == nil {
		return ""
	}
	if msg.From.Username != "" {
		return msg.From.Username
	}
	return msg.From.FirstName
}

// replyBackground 后台回复（独立 30s ctx，不随长轮询 ctx 取消）
func (m *Manager) replyBackground(client *Client, chatID int64, text, scene string) {
	async.GoSafe(func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := client.SendMessage(bgCtx, chatID, text, ""); err != nil {
			log.CtxErrorf(bgCtx, "[telegram] %s reply failed: chatId=%d err=%v", scene, chatID, err)
		}
	})
}

// sendAutoReply 渲染回复模板并发送（后台执行；renderReply 为锁内快照）
func (m *Manager) sendAutoReply(client *Client, sp ChannelSpec, msg *Message, renderReply botrun.ReplyRenderer) {
	bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	reply, err := renderReply(sp.ReplyTemplateID, replyVars(msg))
	if err != nil {
		log.CtxErrorf(bgCtx, "[telegram] render reply failed: %v", err)
		return
	}
	parseMode := sp.ParseMode
	if parseMode == "" {
		parseMode = "HTML"
	}
	if _, err := client.SendMessage(bgCtx, msg.Chat.ID, reply, parseMode); err != nil {
		log.CtxErrorf(bgCtx, "[telegram] auto reply failed: chatId=%d err=%v", msg.Chat.ID, err)
	}
}

// replyVars 组装自动回复模板变量
func replyVars(msg *Message) map[string]string {
	vars := map[string]string{
		"chat_id":    strconv.FormatInt(msg.Chat.ID, 10),
		"message_id": strconv.FormatInt(msg.MessageID, 10),
		"text":       msg.Text,
		"time":       time.Now().Format("2006-01-02 15:04:05"),
	}
	if msg.From != nil {
		vars["from_id"] = strconv.FormatInt(msg.From.ID, 10)
		vars["from_name"] = msg.From.FirstName
		if msg.From.LastName != "" {
			vars["from_name"] = msg.From.FirstName + " " + msg.From.LastName
		}
		if msg.From.Username != "" {
			vars["from_username"] = msg.From.Username
		}
	}
	if msg.Chat.Title != "" {
		vars["chat_title"] = msg.Chat.Title
	}
	vars["chat_type"] = msg.Chat.Type
	return vars
}

// ParseChatID 将字符串 chat_id 解析为 int64（支持负数群组 ID）
func ParseChatID(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}
