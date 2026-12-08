package middleware

// zeus 网关身份读取的语义锁定（middleware#98 收编后走 TrustedHeadersIdentity
// 单点解析）：角色按原样字符串精确匹配 AdminRoles（无数字提取——旧实现
// "1a2"→12 的静默错配畸变是收编动机）；claims 缺失时按匿名兜底。

import (
	"context"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	mw "github.com/oekit/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runRole 起一个挂身份链的最小服务，返回该请求的 GetRole 结果
func runRole(t *testing.T, adminRoles []string, roleHeader string) string {
	t.Helper()
	h := server.Default(server.WithHostPorts("127.0.0.1:0"))
	h.Use(mw.TrustedHeadersIdentity(mw.TrustedIdentityConfig{
		AdminRoles: adminRoles,
		Missing:    mw.AnonymousClaims,
	}))
	h.GET("/ping", func(ctx context.Context, c *app.RequestContext) {
		_, _ = c.Write([]byte(GetRole(c)))
	})
	// 网关形态：UserID 与 Role-IDs 总是一起注入——UserID 缺失时库直接早退匿名
	//（角色头不再解析），测试必须还原该形态
	opts := []ut.Header{{Key: "X-Auth-User-ID", Value: "u-test"}}
	if roleHeader != "" {
		opts = append(opts, ut.Header{Key: "X-Auth-Role-IDs", Value: roleHeader})
	}
	w := ut.PerformRequest(h.Engine, http.MethodGet, "/ping", nil, opts...)
	require.Equal(t, http.StatusOK, w.Code)
	return w.Body.String()
}

func TestGetRole(t *testing.T) {
	admin := []string{"1", "7"} // 启动期定版口径

	cases := map[string]string{
		"":        "user", // 免认证路径无头 → 匿名
		"1":       "admin",
		"7":       "admin",
		"1,2,7":   "admin",
		" 7 , 3 ": "admin", // 空白容忍（trim 后精确匹配）
		"2,3":     "user",
		"abc,1x":  "user", // ★修复：原样匹配不再数字提取（旧实现 1x→1 错配 admin）
		"x,y":     "user",
		"0":       "user", // 0 不在清单
		"17":      "user", // 精确匹配而非包含（7 在清单但 17 不是）
	}
	for header, want := range cases {
		assert.Equal(t, want, runRole(t, admin, header), "header=%q", header)
	}
}

func TestGetRoleDefaultAdmin(t *testing.T) {
	// 未配置超管清单（ParseAdminRoles 空串回落默认 "1"）
	assert.Equal(t, "admin", runRole(t, ParseAdminRoles(""), "1"))
	assert.Equal(t, "user", runRole(t, ParseAdminRoles(""), "2"))
}

func TestParseAdminRoles(t *testing.T) {
	assert.Equal(t, []string{"1"}, ParseAdminRoles(""))          // 空串回落默认
	assert.Equal(t, []string{"1"}, ParseAdminRoles("  ,  "))     // 全空白回落默认
	assert.Equal(t, []string{"1", "7"}, ParseAdminRoles("1, 7")) // trim + 丢空项
	assert.Equal(t, []string{"1x"}, ParseAdminRoles("1x"))       // 原样保留——拼错可见不被洗成 1
}

func TestGetUserIdAnonymous(t *testing.T) {
	// 未挂身份链的裸 RequestContext：claims 缺失按匿名兜底
	ctx := ut.CreateUtRequestContext("GET", "/ping", nil)
	assert.Equal(t, "anonymous", GetUserId(ctx))
	assert.Equal(t, "anonymous", GetUsername(ctx))
	assert.Equal(t, "user", GetRole(ctx))
}
