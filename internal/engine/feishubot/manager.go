// Package feishubot 飞书交互机器人（feishu_app 通道）入站事件管理：
// 经官方 SDK 的 WebSocket 长连接接收 im.message.receive_v1 事件（免公网回调 URL），
// 文本消息按通道配置的回复模板渲染后原会话回复。
package feishubot

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkdispatcher "github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/pkg/botrun"
)

var log = logx.NewSlogLogger("octopus")

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func timeNow() string { return time.Now().Format("2006-01-02 15:04:05") }

// Spec 一个待运行飞书交互通道的规格
type Spec struct {
	ID              uint
	AppID           string
	AppSecret       string
	ReplyTemplateID uint // 入站文本消息自动回复模板（0=不自动回复）
}

// Manager 管理全部 feishu_app 通道的 WS 长连接；同一飞书应用建议只建一条通道
// （多通道共用 app 时事件会被随机分摊到任一连接）。
// 生命周期巡检（增删/规格变化重启）委托 botrun.Runner；本结构只保留连接与回复机制。
type Manager struct {
	runner       *botrun.Runner[Spec]
	LoadChannels func(ctx context.Context) ([]Spec, error)
	// Callbacks 自动回复渲染 + IM 指令处理（Set 方法经提升暴露；锁内快照见 botrun）
	botrun.Callbacks
}

// CommandHandler IM 指令处理器（agent 会话确认等）：返回 handled=true 时以 reply 原文回复
type CommandHandler = botrun.CommandHandler

func New() *Manager {
	m := &Manager{}
	m.runner = &botrun.Runner[Spec]{
		Name:  "feishubot",
		IDOf:  func(sp Spec) uint { return sp.ID },
		Valid: func(sp Spec) bool { return sp.AppID != "" && sp.AppSecret != "" },
		Load: func(ctx context.Context) ([]Spec, error) {
			if m.LoadChannels == nil {
				return nil, nil
			}
			return m.LoadChannels(ctx)
		},
		Start: m.runWS,
	}
	return m
}

// DefaultManager 全局管理器（svc 启动时注入 LoadChannels/renderReply 并周期 Reconcile）
var DefaultManager = New()

// Reconcile 让运行中的 WS 长连接与"启用的 feishu_app 通道集合"对齐（幂等，可周期调用）。
// 通道规格变化（换 AppID/AppSecret/回复模板）会触发重连。
func (m *Manager) Reconcile(ctx context.Context) {
	m.runner.Reconcile(ctx)
}

func (m *Manager) runWS(ctx context.Context, sp Spec) {
	log.CtxInfof(ctx, "[feishubot] ws loop start: channelId=%d", sp.ID)

	client := lark.NewClient(sp.AppID, sp.AppSecret)
	eventDispatcher := larkdispatcher.NewEventDispatcher("", "").
		OnP2MessageReceiveV1(func(ctx context.Context, ev *larkim.P2MessageReceiveV1) error {
			// SDK 回调内联收编（concurrency#146 RunSafeCtx）：panic 转 *PanicError
			// 返回（带 ctx 记日志 + 全局上报），ws 连接不受影响——旧 defer recover 样板退役
			if r := async.RunSafeCtx(ctx, func(c context.Context) {
				m.onMessage(c, sp, client, ev)
			}); r != nil {
				log.CtxErrorf(ctx, "[feishubot] onMessage panic recovered: %v", r)
			}
			return nil
		})

	wsClient := larkws.NewClient(sp.AppID, sp.AppSecret,
		larkws.WithEventHandler(eventDispatcher),
		larkws.WithAutoReconnect(true),
	)
	if err := wsClient.Start(ctx); err != nil {
		log.CtxErrorf(ctx, "[feishubot] ws client exited: channelId=%d, err=%v", sp.ID, err)
	}
}

func (m *Manager) onMessage(ctx context.Context, sp Spec, client *lark.Client, ev *larkim.P2MessageReceiveV1) {
	if ev.Event == nil || ev.Event.Message == nil {
		return
	}
	msg := ev.Event.Message
	if msg.MessageType == nil || *msg.MessageType != "text" {
		return // 仅自动回复文本消息
	}
	// 机器人自己发的消息事件不回复（sender_type=bot）
	if ev.Event.Sender != nil && ev.Event.Sender.SenderType != nil && *ev.Event.Sender.SenderType == "bot" {
		return
	}

	vars := map[string]string{"time": timeNow()}
	from := ""
	if msg.Content != nil {
		var content struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(*msg.Content), &content) == nil {
			vars["content"] = content.Text
		}
	}
	if msg.ChatId != nil {
		vars["chat_id"] = *msg.ChatId
	}
	vars["message_id"] = derefStr(msg.MessageId)
	// 发送人标识（ack 归属）：user_id 优先，回退 open_id
	if ev.Event.Sender != nil && ev.Event.Sender.SenderId != nil {
		if ev.Event.Sender.SenderId.UserId != nil {
			from = *ev.Event.Sender.SenderId.UserId
		} else if ev.Event.Sender.SenderId.OpenId != nil {
			from = *ev.Event.Sender.SenderId.OpenId
		}
	}

	// 指令优先：命中 agent 会话指令（ok/deny/done）时回执指令结果，不走自动回复模板
	renderReply, commandHandler := m.Renderer(), m.Handler()
	if commandHandler != nil {
		if handled, reply := commandHandler(sp.ID, from, vars["chat_id"], vars["content"]); handled {
			if reply != "" {
				m.replyText(ctx, sp, client, derefStr(msg.MessageId), reply)
			}
			return
		}
	}

	// 未配置自动回复模板：不做任何动作（通道仅用于主动触达）
	if sp.ReplyTemplateID == 0 || renderReply == nil {
		return
	}
	reply, err := renderReply(sp.ReplyTemplateID, vars)
	if err != nil {
		log.CtxErrorf(ctx, "[feishubot] render reply failed: channelId=%d, err=%v", sp.ID, err)
		return
	}

	m.replyText(ctx, sp, client, derefStr(msg.MessageId), reply)
}

// replyText 以文本消息回复指定消息
func (m *Manager) replyText(ctx context.Context, sp Spec, client *lark.Client, messageId, text string) {
	req := larkim.NewReplyMessageReqBuilder().
		MessageId(messageId).
		Body(larkim.NewReplyMessageReqBodyBuilder().
			MsgType("text").
			Content(fmt.Sprintf(`{"text":%s}`, mustJSONStr(text))).
			Build()).
		Build()
	resp, err := client.Im.Message.Reply(ctx, req)
	if err != nil {
		log.CtxErrorf(ctx, "[feishubot] reply failed: channelId=%d, err=%v", sp.ID, err)
		return
	}
	if !resp.Success() {
		log.CtxErrorf(ctx, "[feishubot] reply error: channelId=%d, code=%d, msg=%s", sp.ID, resp.Code, resp.Msg)
	}
}

func mustJSONStr(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `""`
	}
	return string(b)
}
