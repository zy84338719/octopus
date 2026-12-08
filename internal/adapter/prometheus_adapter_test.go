package adapter

import (
	"strings"
	"testing"
)

func TestPrometheusAdapter_Type(t *testing.T) {
	a := NewPrometheusChannelAdapter()
	if a.Type() != "prometheus" {
		t.Fatalf("unexpected type: %s", a.Type())
	}
}

func TestPrometheusAdapter_ValidateConfig(t *testing.T) {
	a := NewPrometheusChannelAdapter()

	cases := []struct {
		name    string
		config  map[string]interface{}
		wantErr string
	}{
		{"ok", map[string]interface{}{"token": "abc", "target_channel_ids": []interface{}{1.0, 2.0}}, ""},
		{"missing token", map[string]interface{}{"target_channel_ids": []interface{}{1.0}}, "token"},
		{"empty token", map[string]interface{}{"token": "", "target_channel_ids": []interface{}{1.0}}, "token"},
		{"missing targets", map[string]interface{}{"token": "abc"}, "target_channel_ids"},
		{"empty targets", map[string]interface{}{"token": "abc", "target_channel_ids": []interface{}{}}, "target_channel_ids"},
		{"bad target id", map[string]interface{}{"token": "abc", "target_channel_ids": []interface{}{"x"}}, "target_channel_ids[0]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := a.ValidateConfig(tc.config)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestPrometheusAdapter_SendRejected(t *testing.T) {
	a := NewPrometheusChannelAdapter()
	_, err := a.Send(t.Context(), nil, "hi", "")
	if err == nil || !strings.Contains(err.Error(), "不支持主动发送") {
		t.Fatalf("send should be rejected, got %v", err)
	}
}

func TestPrometheusAdapter_Registered(t *testing.T) {
	InitChannelAdapters()
	if _, ok := GetChannelAdapter("prometheus"); !ok {
		t.Fatal("prometheus adapter should be registered")
	}
}
