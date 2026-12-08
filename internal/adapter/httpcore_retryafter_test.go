package adapter

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestParseRetryAfterHeader 钉住 Retry-After 解析口径（RFC 7231 两形态）：
// delta-seconds 与 HTTP-date 都转成时长；缺失/非法/过去时刻回 0（不产生
// 负等待——负时长传给 time.After 会立即触发，等于放大重试风暴）。
func TestParseRetryAfterHeader(t *testing.T) {
	future := time.Now().Add(120 * time.Second).UTC().Format(http.TimeFormat)
	malformedDate := time.Now().Add(-2 * time.Hour).UTC().Format(http.TimeFormat)

	cases := []struct {
		name  string
		value string
		min   time.Duration
		max   time.Duration
	}{
		{"delta-seconds", "90", 90 * time.Second, 90 * time.Second},
		{"zero", "0", 0, 0},
		{"HTTP-date", future, 115 * time.Second, 125 * time.Second},
		{"过去时刻钳 0", malformedDate, 0, 0},
		{"缺失", "", 0, 0},
		{"非法", "soon", 0, 0},
		{"负数", "-5", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			if tc.value != "" {
				h.Set("Retry-After", tc.value)
			}
			got := parseRetryAfterHeader(h)
			if got < tc.min || got > tc.max {
				t.Fatalf("parseRetryAfterHeader(%q) = %v, want [%v, %v]", tc.value, got, tc.min, tc.max)
			}
		})
	}

	if got := parseRetryAfterHeader(nil); got != 0 {
		t.Fatalf("nil header should be 0, got %v", got)
	}
}

// TestSanitizeHTTPError URL 错误必须丢掉 query：微信 token 获取把 corpsecret
// 放在 query，错误会进 send_log/日志。
func TestSanitizeHTTPError(t *testing.T) {
	raw := &url.Error{
		Op:  "Get",
		URL: "https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&secret=SUPER-SECRET",
		Err: errors.New("context deadline exceeded"),
	}
	got := sanitizeHTTPError(raw).Error()
	if strings.Contains(got, "SUPER-SECRET") || strings.Contains(got, "grant_type") {
		t.Fatalf("query must be stripped, got %q", got)
	}
	if !strings.Contains(got, "api.weixin.qq.com/cgi-bin/token") {
		t.Fatalf("host/path should stay for diagnosis, got %q", got)
	}

	plain := errors.New("boom")
	if sanitizeHTTPError(plain) != plain {
		t.Fatal("non-url error should pass through unchanged")
	}
}
