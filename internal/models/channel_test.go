package models

import (
	"strings"
	"testing"

	"github.com/zy84338719/octopus/pkg/crypto"
)

func TestMain(m *testing.M) {
	crypto.SetKey("channel-model-test-key-000000")
	m.Run()
}

func TestChannel_SensitiveRoundTrip(t *testing.T) {
	ch := &Channel{
		Type:   "webhook",
		Config: `{"webhook_url":"https://example.com/hook","sign_secret":"SEC-abcdef","token":"tok-12345"}`,
	}

	if err := ch.EncryptSensitive(); err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if strings.Contains(ch.Config, "SEC-abcdef") || strings.Contains(ch.Config, "tok-12345") {
		t.Fatalf("sensitive fields should be encrypted: %s", ch.Config)
	}
	if !strings.Contains(ch.Config, "https://example.com/hook") {
		t.Fatalf("non-sensitive fields should stay plaintext: %s", ch.Config)
	}

	if err := ch.DecryptSensitive(); err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	cfg, _ := ch.ParseConfig()
	if cfg.SignSecret != "SEC-abcdef" || cfg.Token != "tok-12345" {
		t.Fatalf("roundtrip mismatch: %+v", cfg)
	}
}

func TestChannel_MaskSensitive(t *testing.T) {
	ch := &Channel{
		Type:   "email",
		Config: `{"smtp_host":"smtp.example.com","password":"super-secret-pwd"}`,
	}
	if err := ch.MaskSensitive(); err != nil {
		t.Fatalf("mask failed: %v", err)
	}
	if strings.Contains(ch.Config, "super-secret-pwd") {
		t.Fatalf("password should be masked: %s", ch.Config)
	}
	cfg, _ := ch.ParseConfig()
	if !strings.Contains(cfg.Password, "****") {
		t.Fatalf("masked password should contain ****, got %q", cfg.Password)
	}
}

func TestChannel_MergeMasked(t *testing.T) {
	existing := &ChannelConfig{SignSecret: "real-secret", Token: "real-token"}
	incoming := &ChannelConfig{SignSecret: "re****ret", Token: "brand-new-token"}
	incoming.MergeMasked(existing, "webhook")

	if incoming.SignSecret != "real-secret" {
		t.Fatalf("masked field should merge back to saved value, got %q", incoming.SignSecret)
	}
	if incoming.Token != "brand-new-token" {
		t.Fatalf("non-masked field should keep incoming value, got %q", incoming.Token)
	}
}

func TestChannel_PrometheusTokenNotSensitive(t *testing.T) {
	ch := &Channel{
		Type:   "prometheus",
		Config: `{"token":"alert-token-abc","target_channel_ids":[1,2]}`,
	}
	if err := ch.EncryptSensitive(); err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	// prometheus 的 token 是 URL 路径凭证，需保持明文以便前端展示完整接入地址
	if !strings.Contains(ch.Config, "alert-token-abc") {
		t.Fatalf("prometheus token should stay plaintext: %s", ch.Config)
	}

	cfg, err := ch.ParseConfig()
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(cfg.TargetChannelIds) != 2 || cfg.TargetChannelIds[0] != 1 {
		t.Fatalf("target ids parsed wrong: %+v", cfg.TargetChannelIds)
	}
}

func TestChannel_ParseEmptyConfig(t *testing.T) {
	ch := &Channel{Config: ""}
	cfg, err := ch.ParseConfig()
	if err != nil || cfg == nil {
		t.Fatalf("empty config should parse to empty struct: %v %v", cfg, err)
	}

	ch.Config = "{bad json"
	if _, err := ch.ParseConfig(); err == nil {
		t.Fatal("invalid json should error")
	}
}
