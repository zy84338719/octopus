package adapter

import (
	"strings"
	"testing"
)

func TestSignRequest_None(t *testing.T) {
	url, headers, patch, err := SignRequest("none", "https://example.com/hook", []byte(`{}`), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if url != "https://example.com/hook" {
		t.Fatalf("url should be unchanged, got %s", url)
	}
	if len(headers) != 0 || patch != nil {
		t.Fatalf("no headers/patch expected, got %v %v", headers, patch)
	}
}

func TestSignRequest_DingtalkQuery(t *testing.T) {
	cfg := &SecurityConfig{SignSecret: "SEC123"}
	url, _, _, err := SignRequest("hmac_sha256_query", "https://oapi.dingtalk.com/robot/send?access_token=abc", []byte(`{}`), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "&timestamp=") || !strings.Contains(url, "&sign=") {
		t.Fatalf("expected timestamp+sign appended, got %s", url)
	}

	// 无 query 时应使用 ? 分隔
	url2, _, _, err := SignRequest("hmac_sha256_query", "https://example.com/hook", []byte(`{}`), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url2, "?timestamp=") {
		t.Fatalf("expected ? separator for url without query, got %s", url2)
	}
}

func TestSignRequest_FeishuBody(t *testing.T) {
	cfg := &SecurityConfig{SignSecret: "SEC123"}
	_, _, patch, err := SignRequest("feishu_sign_body", "https://example.com", []byte(`{}`), cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if patch == nil || patch["sign"] == "" || patch["timestamp"] == "" {
		t.Fatalf("expected sign+timestamp in body patch, got %v", patch)
	}
}

func TestSignRequest_TokenHeader(t *testing.T) {
	cfg := &SecurityConfig{Token: "tok123"}
	_, headers, _, err := SignRequest("token_header", "https://example.com", nil, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if headers["Authorization"] != "Bearer tok123" {
		t.Fatalf("unexpected auth header: %v", headers)
	}
}

func TestSignRequest_KeywordCheck(t *testing.T) {
	cfg := &SecurityConfig{Keywords: []string{"告警"}}
	_, _, _, err := SignRequest("keyword_check", "https://example.com", []byte(`{"msg":"这是一条告警"}`), cfg)
	if err != nil {
		t.Fatalf("payload contains keyword, should pass: %v", err)
	}

	_, _, _, err = SignRequest("keyword_check", "https://example.com", []byte(`{"msg":"普通消息"}`), cfg)
	if err == nil {
		t.Fatal("payload without keyword should fail")
	}
}
