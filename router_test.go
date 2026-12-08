package main

import (
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

// TestInfraRoutesRespond 验证探活/指标路由真实注册且可响应（此前 /health 曾依赖 SPA 回退意外 200）
func TestInfraRoutesRespond(t *testing.T) {
	h := server.Default(server.WithHostPorts("127.0.0.1:0"))
	customizedRegister(h)

	cases := []struct {
		path string
		code int
	}{
		{"/ping", 200},
		{"/health", 200}, // 测试进程 infra.DB/Redis 为 nil → 零 Checker，仍应 200
		{"/buildVersion", 200},
		{"/metrics", 200},
	}
	var lastW *ut.ResponseRecorder
	for _, tc := range cases {
		lastW = ut.PerformRequest(h.Engine, "GET", tc.path, nil)
		if lastW.Code != tc.code {
			t.Fatalf("%s = %d, want %d", tc.path, lastW.Code, tc.code)
		}
	}
	if ct := string(lastW.Result().Header.ContentType()); !strings.Contains(ct, "text/plain") {
		t.Fatalf("/metrics content-type = %q, want text/plain (Prometheus 格式)", ct)
	}
}
