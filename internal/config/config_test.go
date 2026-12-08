package config

import (
	"testing"
	"time"

	oekitconfig "github.com/oekit/core/config"
)

func TestDispatchIngestRateLimitDefaults(t *testing.T) {
	var cfg DispatchConfig
	if got := cfg.GetIngestRateLimitPerMin(); got != 120 {
		t.Fatalf("default ingest rate = %d, want 120", got)
	}
	cfg.IngestRateLimitPerMin = 300
	if got := cfg.GetIngestRateLimitPerMin(); got != 300 {
		t.Fatalf("custom ingest rate = %d, want 300", got)
	}
	if !cfg.GetAsyncIngest() {
		t.Fatal("async ingest should default to enabled")
	}
	if d := cfg.GetWorkerInterval(); d != 2*time.Second {
		t.Fatalf("default worker interval = %v, want 2s", d)
	}
}

func TestServerConfigDefaults(t *testing.T) {
	var cfg ServerConfig
	cases := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"read timeout", cfg.GetReadTimeout(), 30 * time.Second},
		{"write timeout", cfg.GetWriteTimeout(), 30 * time.Second},
		{"idle timeout", cfg.GetIdleTimeout(), 120 * time.Second},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("%s = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if got := cfg.GetMaxRequestBodyBytes(); got != 4<<20 {
		t.Fatalf("max body = %d, want %d", got, 4<<20)
	}
}

func TestServerConfigCustom(t *testing.T) {
	cfg := ServerConfig{
		ReadTimeoutSec:   5,
		WriteTimeoutSec:  6,
		IdleTimeoutSec:   7,
		MaxRequestBodyMB: 16,
	}
	if cfg.GetReadTimeout() != 5*time.Second || cfg.GetWriteTimeout() != 6*time.Second ||
		cfg.GetIdleTimeout() != 7*time.Second {
		t.Fatal("custom timeouts not honored")
	}
	if got := cfg.GetMaxRequestBodyBytes(); got != 16<<20 {
		t.Fatalf("custom max body = %d, want %d", got, 16<<20)
	}
}

func TestLoadLocalConfigStrict(t *testing.T) {
	// 严格模式回归：仓库自带 etc/config-local.yaml 必须干净通过 WithStrict
	//（未知键拒载），防止配置键名笔误再次静默以零值起服
	var cfg Config
	if err := oekitconfig.LoadFile("../../etc/config-local.yaml", &cfg, oekitconfig.WithStrict()); err != nil {
		t.Fatalf("strict load etc/config-local.yaml: %v", err)
	}
	if cfg.Port != 19015 {
		t.Fatalf("local port = %d, want 19015", cfg.Port)
	}
	if cfg.Rpc.GetPort() != 19016 {
		t.Fatalf("local rpc port = %d, want 19016", cfg.Rpc.GetPort())
	}
	if !cfg.NNS.Enabled || !cfg.NNS.MockMode {
		t.Fatalf("local nns should be enabled+mock, got enabled=%v mock=%v", cfg.NNS.Enabled, cfg.NNS.MockMode)
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	var cfg Config
	err := oekitconfig.Unmarshal([]byte("Name: x\nHost: 0.0.0.0\nPort: 1\nno_such_key: 1\n"), &cfg, oekitconfig.WithStrict())
	if err == nil {
		t.Fatal("strict mode should reject unknown key")
	}
}
