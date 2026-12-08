// Package wecombot 企业微信智能机器人（AIBot）管理器：
// per-channel WS 长连接收消息，文本消息按通道配置的回复模板渲染后原会话流式回复；
// 出站触达经运行中的 WS 连接发送（SendMarkdown）。
package wecombot

import (
	"context"
	"fmt"
	"sync"
	"time"

	aibot "github.com/go-sphere/wecom-aibot-go-sdk/aibot"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/pkg/botrun"
)

var log = logx.NewSlogLogger("octopus")

// Spec 一个待运行 wecom_bot 通道的规格
type Spec struct {
	ID              uint
	BotID           string
	Secret          string
	ReplyTemplateID uint // 入站文本消息自动回复模板（0=不自动回复）
}

// ReplyRenderer 自动回复渲染器：由上层注入（消息模板渲染）
type ReplyRenderer func(templateId uint, vars map[string]string) (string, error)

// CommandHandler IM 指令处理器（agent 会话确认等）：返回 handled=true 时以 reply 原文回复，不再走自动回复模板
type CommandHandler func(channelID uint, from, chatID, text string) (handled bool, reply string)

// Manager 管理全部 wecom_bot 通道的 WS 长连接。
// 生命周期巡检（增删/规格变化重启）委托 botrun.Runner；本结构只保留连接机制与出站触达。
type Manager struct {
	mu           sync.RWMutex
	runner       *botrun.Runner[Spec]
	clients      map[uint]*aibot.WSClient // channelID → 运行中的客户端（出站触达用）
	LoadChannels func(ctx context.Context) ([]Spec, error)
	// Callbacks 自动回复渲染 + IM 指令处理（Set 方法经提升暴露；锁内快照见 botrun）
	botrun.Callbacks
}

// DefaultManager 全局管理器
var DefaultManager = New()

func New() *Manager {
	m := &Manager{
		clients: map[uint]*aibot.WSClient{},
	}
	m.runner = &botrun.Runner[Spec]{
		Name:  "wecombot",
		IDOf:  func(sp Spec) uint { return sp.ID },
		Valid: func(sp Spec) bool { return sp.BotID != "" && sp.Secret != "" },
		Load: func(ctx context.Context) ([]Spec, error) {
			if m.LoadChannels == nil {
				return nil, nil
			}
			return m.LoadChannels(ctx)
		},
		Start: m.runLoop,
		Stop:  m.stopClient,
	}
	return m
}

// stopClient 通道循环停止后断开并移除 WS 客户端
func (m *Manager) stopClient(channelID uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cli, ok := m.clients[channelID]; ok {
		cli.Disconnect()
		delete(m.clients, channelID)
	}
}

// Reconcile 让运行中的 WS 长连接与"启用的 wecom_bot 通道集合"对齐（幂等，可周期调用）。
// 通道规格变化（换 BotID/Secret/回复模板）会触发重连。
func (m *Manager) Reconcile(ctx context.Context) {
	m.runner.Reconcile(ctx)
}

func (m *Manager) runLoop(ctx context.Context, sp Spec) {
	channelID := sp.ID
	log.CtxInfof(ctx, "[wecombot] ws loop start: channelId=%d", channelID)

	cli := aibot.NewWSClient(aibot.WSClientOptions{
		BotID:                sp.BotID,
		Secret:               sp.Secret,
		MaxReconnectAttempts: -1, // 断线无限重连（触达依赖此连接）
	})

	m.mu.Lock()
	m.clients[channelID] = cli
	m.mu.Unlock()

	cli.OnConnected(func() {
		log.CtxInfof(ctx, "[wecombot] connected: channelId=%d", channelID)
	})
	cli.OnDisconnected(func(reason string) {
		log.CtxWarnf(ctx, "[wecombot] disconnected: channelId=%d, reason=%s", channelID, reason)
	})

	cli.OnMessageText(func(frame *aibot.WsFrame) {
		// SDK 回调内联收编（concurrency#146 RunSafeCtx）：同步执行、panic 转
		// *PanicError 返回（带 ctx 记日志 + 全局 handler 照常上报）——事件处理
		// 任何 panic 都不影响 ws 连接。替代旧 defer recover 样板。
		if r := async.RunSafeCtx(ctx, func(c context.Context) {
			m.handleTextMessage(c, cli, sp, channelID, frame)
		}); r != nil {
			log.CtxErrorf(ctx, "[wecombot] onMessageText panic recovered: %v", r)
		}
	})

	if err := cli.Connect(); err != nil {
		log.CtxErrorf(ctx, "[wecombot] connect failed: channelId=%d, err=%v", channelID, err)
	}
}

// handleTextMessage 单条文本消息处理：解析 → 指令优先 → 自动回复模板
func (m *Manager) handleTextMessage(ctx context.Context, cli *aibot.WSClient, sp Spec, channelID uint, frame *aibot.WsFrame) {
	var msg aibot.TextMessage
	if err := aibot.ParseMessageBody(frame, &msg); err != nil {
		log.CtxErrorf(ctx, "[wecombot] parse text message failed: %v", err)
		return
	}
	renderReply, commandHandler := m.Renderer(), m.Handler()
	// 指令优先：命中 agent 会话指令（ok/deny/done）时回执指令结果，不走自动回复模板
	if commandHandler != nil {
		if handled, reply := commandHandler(channelID, msg.From.UserID, msg.ChatID, msg.Text.Content); handled {
			if reply != "" {
				streamID := fmt.Sprintf("octopus_%s", frame.Headers.ReqID)
				if _, err := cli.ReplyStream(frame, streamID, reply, true, nil, nil); err != nil {
					log.CtxErrorf(ctx, "[wecombot] reply command failed: %v", err)
				}
			}
			return
		}
	}
	if renderReply == nil {
		return
	}
	reply, err := renderReply(sp.ReplyTemplateID, map[string]string{
		"content": msg.Text.Content,
		"chat_id": msg.ChatID,
		"from":    msg.From.UserID,
		"time":    time.Now().Format("2006-01-02 15:04:05"),
	})
	if err != nil {
		log.CtxErrorf(ctx, "[wecombot] render reply failed: %v", err)
		return
	}
	streamID := fmt.Sprintf("octopus_%s", frame.Headers.ReqID)
	if _, err := cli.ReplyStream(frame, streamID, reply, true, nil, nil); err != nil {
		log.CtxErrorf(ctx, "[wecombot] reply stream failed: %v", err)
	}
}
