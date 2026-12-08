package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"

	"github.com/oekit/pkg/container"
	"github.com/oekit/pkg/encoding"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// FeishuAppAdapter 飞书自建应用交互机器人：使用官方 SDK
// （github.com/larksuite/oapi-sdk-go/v3，内部管理 tenant_access_token），
// 发送文本/富文本/interactive 卡片，支持 chat_id/open_id 目标。
type FeishuAppAdapter struct{}

func NewFeishuAppAdapter() *FeishuAppAdapter { return &FeishuAppAdapter{} }

func (a *FeishuAppAdapter) Type() string { return "feishu_app" }

func (a *FeishuAppAdapter) ValidateConfig(config map[string]interface{}) error {
	for _, k := range []string{"app_id", "app_secret", "receive_id"} {
		if v, _ := config[k].(string); v == "" {
			return fmt.Errorf("%s is required", k)
		}
	}
	return nil
}

// isFeishuCardJSON 判断内容是否已是飞书卡片 JSON（interactive 卡片直接作为 content 发送）
func isFeishuCardJSON(content string) bool {
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(content), &m); err != nil {
		return false
	}
	if t, ok := m["type"].(string); ok && t == "interactive" {
		return true
	}
	if _, ok := m["elements"]; ok {
		return true
	}
	return false
}

// CardMsgType CardBuilder 能力的原生消息类型（sendOnce 升级后改传此类型）
func (a *FeishuAppAdapter) CardMsgType() string { return "interactive" }

// BuildCard CardBuilder（P3⑤ 同源多格式）：把渲染后的 markdown（RichDoc 约定子集）
// 升级为飞书 interactive 卡片 JSON。字段 → 两列 field，按钮 → action button，
// 正文 → markdown element；无可解析结构（空文档）返回 ok=false 由调用方回退。
func (a *FeishuAppAdapter) BuildCard(content string) (string, bool) {
	doc := ParseRichDoc(content)
	if doc.IsEmpty() {
		return "", false
	}

	elements := make([]map[string]interface{}, 0, 3)

	// 字段区（两列）
	if len(doc.Fields) > 0 {
		fields := make([]map[string]interface{}, 0, len(doc.Fields))
		for _, kv := range doc.Fields {
			fields = append(fields, map[string]interface{}{
				"is_short": true,
				"text": map[string]interface{}{
					"tag":     "lark_md",
					"content": fmt.Sprintf("**%s**\n%s", kv[0], kv[1]),
				},
			})
		}
		elements = append(elements, map[string]interface{}{"tag": "div", "fields": fields})
	}

	// 正文区
	if len(doc.Body) > 0 {
		elements = append(elements, map[string]interface{}{
			"tag": "div",
			"text": map[string]interface{}{
				"tag":     "lark_md",
				"content": strings.Join(doc.Body, "\n"),
			},
		})
	}

	// 动作区
	if len(doc.Buttons) > 0 {
		actions := make([]map[string]interface{}, 0, len(doc.Buttons))
		for _, b := range doc.Buttons {
			actions = append(actions, map[string]interface{}{
				"tag": "button",
				"text": map[string]interface{}{
					"tag":     "plain_text",
					"content": b.Text,
				},
				"type": "primary",
				"url":  b.URL,
			})
		}
		elements = append(elements, map[string]interface{}{"tag": "action", "actions": actions})
	}

	card := map[string]interface{}{"elements": elements}
	if doc.Title != "" {
		card["header"] = map[string]interface{}{
			"title": map[string]interface{}{
				"tag":     "plain_text",
				"content": doc.Title,
			},
			"template": "blue",
		}
	}
	return mustJSON(card), true
}

// mustJSON 任意值序列化为 JSON 值（用于把文本嵌入消息体）
func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `""`
	}
	return string(b)
}

// feishuClients 按 (app_id, secret 指纹) 缓存 SDK Client（token 生命周期由 SDK
// 内部管理）。键必须含 secret 指纹：同 app_id 轮换 secret 后旧 client 会一直
// 用旧凭证刷新 token，直到进程重启。
var feishuClients = container.NewMap[string, *lark.Client]()

func feishuClient(appId, appSecret string) *lark.Client {
	// LoadOrStore 原子建 client：并发首访同一 (app_id, secret) 只造一个 SDK Client
	// （此前 Load+Store 是两步，并发下会各造一个、token 各自刷新）。
	key := appId + ":" + encoding.Sha256(appSecret)[:16]
	c, _ := feishuClients.LoadOrStore(key, lark.NewClient(appId, appSecret))
	return c
}

func (a *FeishuAppAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	client := feishuClient(cfg.AppId, cfg.AppSecret)

	// 消息类型：interactive 卡片内容直接作为 content；否则包装为文本消息
	effective := msgType
	if effective == "" {
		effective = cfg.MsgType
	}
	if effective == "" {
		effective = "text"
	}
	msgContent := content
	if effective == "text" && isFeishuCardJSON(content) {
		effective = "interactive"
	}
	if effective == "text" {
		msgContent = fmt.Sprintf(`{"text":%s}`, mustJSON(content))
	}

	receiveIDType := cfg.ReceiveIdType
	if receiveIDType == "" {
		receiveIDType = "chat_id"
	}

	req := larkim.NewCreateMessageReqBuilder().
		ReceiveIdType(receiveIDType).
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(cfg.ReceiveId).
			MsgType(effective).
			Content(msgContent).
			Build()).
		Build()

	resp, err := client.Im.Message.Create(ctx, req)

	result.Duration = time.Since(start).Milliseconds()

	if err != nil {
		result.Error = err
		return result, err
	}
	result.StatusCode = resp.StatusCode
	result.ResponseBody = string(resp.RawBody)

	if !resp.Success() {
		result.Error = fmt.Errorf("feishu_app send error: %d %s", resp.Code, resp.Msg)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *FeishuAppAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.AppId == "" || cfg.AppSecret == "" || cfg.ReceiveId == "" {
		return false, "App ID / App Secret / 接收目标 ID 未配置完整"
	}
	return true, fmt.Sprintf("飞书应用 %s → %s(%s)", cfg.AppId, cfg.ReceiveId, cfg.ReceiveIdType)
}
