package middleware

// zeus 统一网关鉴权模式：
// 认证（JWT 验签 + 黑名单）与粗粒度授权（RBAC）由 zeus 网关 + iam 负责，
// octopus 从网关注入的 X-Auth-* 请求头读取可信身份。
// 免认证路径（webhook/task/trigger）不注入身份头，claims 为显式匿名。
//
// 身份解析单点在 mw.TrustedHeadersIdentity（main.go 全局注册，middleware#98
// 收编）：入口一次解析 → claims（ctx + RequestContext 双写），本包 Get* 只做
// 读取。此前逐 handler 读头 + 每请求重复解析角色列表 + 宽容数字提取
// （"1a2"→12 静默错配 admin）的手搓解析全部退役；角色按原样字符串精确
// 匹配 AdminRoles，脏输入由库的 BadRoles 策略显式处置（默认拒载）。

import (
	"github.com/cloudwego/hertz/pkg/app"
	mw "github.com/oekit/middleware"
	"github.com/oekit/pkg/stringx"
)

// DefaultAdminRoleIDs 默认超管角色（与旧 SetAdminRoleIDs 空串早退语义对齐：
// 未配置 = 仅角色 "1" 为 admin）。
var DefaultAdminRoleIDs = []string{"1"}

// ParseAdminRoles 逗号分隔的超管角色 ID → 精确匹配清单（trim + 丢空项；
// 全空白回落默认）。角色按原样字符串参与匹配，无数字提取——拼错的配置
// 不会再被静默洗成另一个角色（fail-closed，admin 锁死可见而非错配）。
func ParseAdminRoles(csv string) []string {
	out := stringx.SplitCSVNonEmpty(csv)
	if len(out) == 0 {
		return DefaultAdminRoleIDs
	}
	return out
}

// ---- 身份上下文读取（供 handler 与 /api/v2/user/info 使用） ----
// claims 缺失（中间件未注册，如裸 RequestContext 的单测）按匿名语义兜底。

// GetUserId 当前请求用户 ID；无身份返回 "anonymous"
func GetUserId(c *app.RequestContext) string {
	if claims, ok := mw.ClaimsFromRequestContext(c); ok && claims.UserID != "" {
		return claims.UserID
	}
	return "anonymous"
}

// GetUsername 当前请求用户名；无身份返回 "anonymous"
func GetUsername(c *app.RequestContext) string {
	if claims, ok := mw.ClaimsFromRequestContext(c); ok && claims.Username != "" {
		return claims.Username
	}
	return "anonymous"
}

// GetRole 当前请求角色："admin"（IsAdmin，启动期口径）或 "user"。
// IsAdmin 由 TrustedHeadersIdentity 按 AdminRoles 启动期定版判定——
// 覆写口（APIKeyAuth）按同一口径重算、不采信外部传入，热更角色配置
// 不会造成新旧请求口径交替。
func GetRole(c *app.RequestContext) string {
	if claims, ok := mw.ClaimsFromRequestContext(c); ok && claims.IsAdmin {
		return "admin"
	}
	return "user"
}
