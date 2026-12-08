package adapter

import "testing"

// TestValidateOpenClawGateway OpenClaw 网关仅允许本机回环：该字段经通道 CRUD
// 由普通用户可写，放开即任意内网 POST（SSRF）。
func TestValidateOpenClawGateway(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:18789",
		"http://localhost:18789",
		"https://[::1]:18789",
	}
	for _, raw := range valid {
		if err := validateOpenClawGateway(raw); err != nil {
			t.Fatalf("%q should be allowed, got %v", raw, err)
		}
	}
	invalid := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.5:18789",
		"http://192.168.1.10:18789",
		"http://example.com",
		"ftp://127.0.0.1:18789",
		"http://",
	}
	for _, raw := range invalid {
		if err := validateOpenClawGateway(raw); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}
