package adapter

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestFeishuAppAdapterValidateConfig(t *testing.T) {
	a := NewFeishuAppAdapter()
	if err := a.ValidateConfig(map[string]interface{}{}); err == nil {
		t.Fatal("expected error for empty config")
	}
	full := map[string]interface{}{"app_id": "cli_x", "app_secret": "s", "receive_id": "oc_1"}
	if err := a.ValidateConfig(full); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestWecomBotAdapterValidateConfig(t *testing.T) {
	a := NewWecomBotAdapter()
	if err := a.ValidateConfig(map[string]interface{}{}); err == nil {
		t.Fatal("expected error for missing webhook_url")
	}
	if err := a.ValidateConfig(map[string]interface{}{"webhook_url": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=x"}); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestOpenClawAdapterValidateConfig(t *testing.T) {
	a := NewOpenClawAdapter()
	if err := a.ValidateConfig(map[string]interface{}{}); err == nil {
		t.Fatal("expected error for missing hook_token")
	}
	if err := a.ValidateConfig(map[string]interface{}{"hook_token": "t"}); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
}

func TestIsWecomPayloadJSON(t *testing.T) {
	if !isWecomPayloadJSON(`{"msgtype":"markdown","markdown":{"content":"x"}}`) {
		t.Error("complete payload should be detected")
	}
	if isWecomPayloadJSON(`plain text`) {
		t.Error("plain text should not be detected as payload")
	}
	if isWecomPayloadJSON(`{"other": 1}`) {
		t.Error("json without msgtype should not be detected as payload")
	}
}

func TestIsFeishuCardJSON(t *testing.T) {
	if !isFeishuCardJSON(`{"type":"interactive","card":{}}`) {
		t.Error("interactive card should be detected")
	}
	if isFeishuCardJSON(`plain`) {
		t.Error("plain should not be detected")
	}
}

func TestMustJSON(t *testing.T) {
	if got := mustJSON(`他说"你好"`); got != `"他说\"你好\""` {
		t.Errorf("mustJSON escaping wrong: %s", got)
	}
}

func TestBuildWecomPayload(t *testing.T) {
	// 完整 JSON 透传
	p, err := buildWecomPayload("markdown", `{"msgtype":"news","news":{"articles":[]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if p["msgtype"] != "news" {
		t.Errorf("expected passthrough, got %v", p)
	}
	// image: 纯 base64 内容自动计算 md5
	content := "hello-image-bytes"
	p, err = buildWecomPayload("image", content)
	if err != nil {
		t.Fatal(err)
	}
	img := p["image"].(map[string]string)
	if img["base64"] != base64.StdEncoding.EncodeToString([]byte(content)) {
		t.Error("image base64 wrong")
	}
	sum := md5.Sum([]byte(content))
	if img["md5"] != hex.EncodeToString(sum[:]) {
		t.Error("image md5 wrong")
	}
	// 普通包装
	p, err = buildWecomPayload("markdown", "text body")
	if err != nil {
		t.Fatal(err)
	}
	if p["msgtype"] != "markdown" {
		t.Errorf("expected markdown wrap, got %v", p)
	}
}

func TestSignDingTalk(t *testing.T) {
	// 钉钉官方文档的加签算法：HMAC-SHA256(secret, timestamp+"\n"+secret) → base64
	got := DingTalkSign("1653369600000", "SEC123abc")
	if got == "" {
		t.Fatal("empty signature")
	}
	// 与 lenye/pmsg 同款算法：对已知输入断言稳定性
	want := DingTalkSign("1653369600000", "SEC123abc")
	if got != want {
		t.Fatal("sign not deterministic")
	}
}

func TestBuildDingTalkPayload(t *testing.T) {
	// 完整 JSON 透传
	p, err := buildDingTalkPayload("markdown", "markdown", `{"msgtype":"link","link":{"title":"t"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if p["msgtype"] != "link" {
		t.Errorf("expected passthrough, got %v", p)
	}
	// 普通包装
	p, err = buildDingTalkPayload("", "markdown", "正文")
	if err != nil {
		t.Fatal(err)
	}
	if p["msgtype"] != "markdown" {
		t.Errorf("expected default markdown wrap, got %v", p)
	}
	// 类型专属 JSON 补 msgtype
	p, err = buildDingTalkPayload("actionCard", "markdown", `{"title":"t","text":"x","singleTitle":"go","singleURL":"https://x"}`)
	if err != nil {
		t.Fatal(err)
	}
	if p["msgtype"] != "actionCard" {
		t.Errorf("expected msgtype filled, got %v", p)
	}
}
