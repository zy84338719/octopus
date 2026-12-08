package middleware

// 网关信任头立证（oekit middleware smartauth #169/#261，opt-in 收编）：
// TrustedHeadersIdentity 只做「头→身份」解析、不验签——X-Auth-* 的信任
// 依赖网关覆盖写客户端同名头（网络拓扑边界）。本文件在身份链之前加一道
// 立证校验：呈现立证的请求必须通过 HMAC 签名（+时间窗防重放）或内网来源
// 之一，验不过按伪造处理（401 + 库侧剥头）——直连后端伪造 X-Auth-* 的
// 冒充面在 octopus 侧关闭，不再只依赖「客户端到不了后端」。
//
// 形态是 thin wrapper 而非整体换 SmartAuth（评估记录）：
//   - SmartAuth AuthModeGatewayOnly 对「未呈现立证」也 401，会打掉免认证
//     路径（webhook/task trigger/探活——网关 skip_auth 不注入头）与本地
//     开发直连形态；octopus 需要「未呈现=照旧落 Missing=AnonymousClaims」。
//   - 呈现了却验不过 = 可疑流量（客户端伪造或网关密钥/拓扑漂移）→ 401，
//     与 SmartAuth AuthModeAuto 的 #184 定版同口径。

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/oekit/logx"
	mw "github.com/oekit/middleware"

	"github.com/zy84338719/octopus/internal/config"
)

// gatewayLog 立证失败是安全信号（客户端伪造或网关密钥/拓扑漂移）——
// 401 本身静默，这条 Warn 是排障唯一线索。
var gatewayLog = logx.NewSlogLogger("octopus-gateway")

// BuildGatewayTrust 启动期把 YAML 配置解析为 mw.GatewayTrust。
// CIDR 文法非法直接返回错误（启动失败，与 outbound.allow_cidrs 同口径）。
func BuildGatewayTrust(cfg config.GatewayTrustConfig) (mw.GatewayTrust, error) {
	t := mw.GatewayTrust{
		Secret:        []byte(cfg.Secret),
		TrustLoopback: cfg.TrustLoopback,
	}
	for _, s := range cfg.TrustedSources {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return mw.GatewayTrust{}, fmt.Errorf("zeus.gateway_trust.trusted_sources %q: %w", s, err)
		}
		t.TrustedSources = append(t.TrustedSources, p)
	}
	return t, nil
}

// GatewayTrustVerify 立证校验中间件（BuildGatewayTrust 产出的 trust 启动期
// 固定，中间件闭包持有）。必须注册在 mw.TrustedHeadersIdentity 之前：
//   - 未呈现立证（UID/Signature 头均缺席——免认证路径/网关未注入）→ 放行，
//     后续身份链按 Missing 策略走（与未开启本开关时行为一致）；
//   - 呈现立证 → VerifyGatewayTrust：签名+时间窗 或 内网来源 至少一成立
//     才放行（身份头保留、Signature/Timestamp 已被库剥除）；验不过 401 +
//     库侧已剥全部信任头（伪造头进不了后续链路）。
//
// 呈现判定直接消费库侧导出的 mw.GatewayTrustPresented（middleware v0.21.0
// #284，原 #184 折叠条件的单源化出口）：UID/Signature 任一非空、或任一信任
// 头多值走私，均视为呈现——多值走私落呈现分支后由 verify 的多值检查
// fail-closed 拒绝。
func GatewayTrustVerify(trust mw.GatewayTrust) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		if !mw.GatewayTrustPresented(trust, c) {
			c.Next(ctx) // 未呈现：免认证路径/无头请求照旧
			return
		}
		if _, ok := mw.VerifyGatewayTrust(trust, c); !ok {
			gatewayLog.CtxWarn(ctx, "gateway trust verification failed",
				"path", string(c.Path()), "remote", c.RemoteAddr().String())
			mw.ErrorResp(c, 401, "unauthorized")
			return
		}
		c.Next(ctx)
	}
}
