package middleware

// 网关信任头立证中间件（middleware smartauth #169/#261 收编）的语义锁定：
// 呈现立证必须验过（签名/来源），验不过 401+剥头；未呈现照旧放行给
// TrustedHeadersIdentity 的 Missing 策略（免认证路径零回归）。
// 形态是 thin wrapper（整体换 SmartAuth GatewayOnly 会打掉未呈现路径——
// 评估记录见 gatewaytrust.go 头注释）。

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/network"
	mw "github.com/oekit/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zy84338719/octopus/internal/config"
)

// fakeConn 只为测试覆盖 RemoteAddr（来源立证的输入）：嵌入 network.Conn
// 接口满足类型面，未实现方法调用即 panic——本测试面只用 RemoteAddr。
type fakeConn struct {
	network.Conn
	addr net.Addr
}

func (f *fakeConn) RemoteAddr() net.Addr { return f.addr }

// newTrustCtx 构造带指定对端地址与头的 RequestContext（复用库内测试形态）：
// remoteIP 为空表示不 SetConn（对端为 zeroTCPAddr，非回环、来源立证不成立）。
func newTrustCtx(t *testing.T, method, path, remoteIP string, headers ...ut.Header) *app.RequestContext {
	t.Helper()
	c := app.NewContext(0)
	c.Request.SetMethod(method)
	c.Request.URI().SetPath(path)
	for _, h := range headers {
		c.Request.Header.Set(h.Key, h.Value)
	}
	if remoteIP != "" {
		c.SetConn(&fakeConn{addr: &net.TCPAddr{IP: net.ParseIP(remoteIP), Port: 4242}})
	}
	return c
}

// signedTrustCtx 构造「网关侧已签名」的请求：身份头 + Timestamp →
// mw.GatewaySign（与库内 Verify 同一份规范串实现）→ Signature 头。
func signedTrustCtx(t *testing.T, trust mw.GatewayTrust, method, path, remoteIP string, headers ...ut.Header) *app.RequestContext {
	t.Helper()
	all := append([]ut.Header{
		{Key: "X-Auth-Timestamp", Value: strconv.FormatInt(time.Now().Unix(), 10)},
	}, headers...)
	c := newTrustCtx(t, method, path, remoteIP, all...)
	sig, err := mw.GatewaySign(trust, c)
	require.NoError(t, err, "GatewaySign")
	c.Request.Header.Set("X-Auth-Signature", sig)
	return c
}

// runVerify 直驱中间件（app.NewContext 无后续链，c.Next 即 no-op）。
// 返回是否被拒（401）。
func runVerify(t *testing.T, trust mw.GatewayTrust, c *app.RequestContext) bool {
	t.Helper()
	GatewayTrustVerify(trust)(context.Background(), c)
	return c.Response.StatusCode() == 401
}

// TestGatewayTrustVerify_ValidSignatureAttests 签名立证通过：身份头保留、
// Signature/Timestamp 被库消费剥除（防下游二次解释出第二种口径）。
func TestGatewayTrustVerify_ValidSignatureAttests(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret"), TrustLoopback: boolPtr(false)}
	c := signedTrustCtx(t, trust, "GET", "/api/v2/channel/list", "10.0.0.7",
		ut.Header{Key: "X-Auth-User-ID", Value: "u42"},
		ut.Header{Key: "X-Auth-Username", Value: "alice"},
		ut.Header{Key: "X-Auth-Role-IDs", Value: "1,2"},
	)

	require.False(t, runVerify(t, trust, c), "合法签名应放行")
	assert.Equal(t, "u42", string(c.GetHeader("X-Auth-User-ID")), "身份头应保留（已立证）")
	assert.Empty(t, c.GetHeader("X-Auth-Signature"), "Signature 应被消费剥除")
	assert.Empty(t, c.GetHeader("X-Auth-Timestamp"), "Timestamp 应被消费剥除")
	assert.Equal(t, "1,2", string(c.GetHeader("X-Auth-Role-IDs")), "角色头保留供身份链解析")
}

// TestGatewayTrustVerify_ForgedSignatureRejected 伪造签名（回环豁免关闭，
// 签名是唯一立证）：401 且全部信任头剥净——伪造头进不了后续身份链。
func TestGatewayTrustVerify_ForgedSignatureRejected(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret"), TrustLoopback: boolPtr(false)}
	c := newTrustCtx(t, "GET", "/api/v2/channel/list", "10.0.0.7",
		ut.Header{Key: "X-Auth-User-ID", Value: "admin"},
		ut.Header{Key: "X-Auth-Role-IDs", Value: "1"},
		ut.Header{Key: "X-Auth-Signature", Value: "bm90LWEtcmVhbC1zaWduYXR1cmU="},
		ut.Header{Key: "X-Auth-Timestamp", Value: strconv.FormatInt(time.Now().Unix(), 10)},
	)

	require.True(t, runVerify(t, trust, c), "伪造签名应 401")
	assert.Empty(t, c.GetHeader("X-Auth-User-ID"), "失败路径必须剥净全部信任头")
	assert.Empty(t, c.GetHeader("X-Auth-Role-IDs"))
}

// TestGatewayTrustVerify_NotPresentedPassesThrough 未呈现立证（UID/Signature
// 均缺席）→ 放行给身份链 Missing 策略——免认证路径（webhook/task trigger/
// 探活，网关 skip_auth 不注入头）与本地直连的存量行为零回归。此形态正是
// 不整体换 SmartAuth GatewayOnly（未呈现也 401）的原因。
func TestGatewayTrustVerify_NotPresentedPassesThrough(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret"), TrustLoopback: boolPtr(false)}
	c := newTrustCtx(t, "POST", "/api/v2/webhook/alert/tok", "203.0.113.9",
		ut.Header{Key: "X-Auth-Role-IDs", Value: "1"}, // 孤立角色头不构成呈现
	)

	require.False(t, runVerify(t, trust, c), "未呈现应放行（后续身份链按匿名处置）")
	assert.Equal(t, "1", string(c.GetHeader("X-Auth-Role-IDs")), "未呈现路径不动请求头")
}

// TestGatewayTrustVerify_LoopbackSourceAttests 回环来源立证（缺省
// TrustLoopback=nil 沿用库语义：回环恒可信）：网关/边车同机形态免签名放行。
func TestGatewayTrustVerify_LoopbackSourceAttests(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret")} // nil TrustLoopback
	c := newTrustCtx(t, "GET", "/api/v2/inbox/list", "127.0.0.1",
		ut.Header{Key: "X-Auth-User-ID", Value: "u42"},
	)

	require.False(t, runVerify(t, trust, c), "回环来源应免签名放行")
	assert.Equal(t, "u42", string(c.GetHeader("X-Auth-User-ID")))
}

// TestGatewayTrustVerify_LoopbackDisabledRejectsUnsigned #261 语义经本
// wrapper 同样生效：TrustLoopback=false 时回环仅带头不再可信（同机任意
// 进程冒充面关死）——生产开启本开关时应显式置 false + 网关签名。
func TestGatewayTrustVerify_LoopbackDisabledRejectsUnsigned(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret"), TrustLoopback: boolPtr(false)}
	c := newTrustCtx(t, "GET", "/api/v2/inbox/list", "127.0.0.1",
		ut.Header{Key: "X-Auth-User-ID", Value: "admin"},
	)

	require.True(t, runVerify(t, trust, c), "回环豁免关闭后未签名必须 401")
	assert.Empty(t, c.GetHeader("X-Auth-User-ID"))
}

// TestGatewayTrustVerify_MultiValueSmuggledRejected 多值信任头（同名头
// 注入走私）：即使其中混入合法签名也 fail-closed 拒绝。
func TestGatewayTrustVerify_MultiValueSmuggledRejected(t *testing.T) {
	trust := mw.GatewayTrust{Secret: []byte("gateway-secret"), TrustLoopback: boolPtr(false)}
	c := signedTrustCtx(t, trust, "GET", "/api/v2/channel/list", "10.0.0.7",
		ut.Header{Key: "X-Auth-User-ID", Value: "u42"},
	)
	c.Request.Header.Add("X-Auth-User-ID", "admin") // 第二个同名头：走私注入

	require.True(t, runVerify(t, trust, c), "多值信任头应按伪造拒绝")
}

// TestBuildGatewayTrust 配置解析：CIDR 文法非法启动即失败（与
// outbound.allow_cidrs 同口径）；TrustLoopback 三态透传。
func TestBuildGatewayTrust(t *testing.T) {
	off := false
	got, err := BuildGatewayTrust(config.GatewayTrustConfig{
		Enabled:        true,
		Secret:         "s3cr3t",
		TrustedSources: []string{"10.20.0.0/16", "fd00::/8"},
		TrustLoopback:  &off,
	})
	require.NoError(t, err)
	assert.Equal(t, []byte("s3cr3t"), got.Secret)
	require.Len(t, got.TrustedSources, 2)
	assert.Equal(t, "10.20.0.0/16", got.TrustedSources[0].String())
	require.NotNil(t, got.TrustLoopback)
	assert.False(t, *got.TrustLoopback)

	_, err = BuildGatewayTrust(config.GatewayTrustConfig{
		Enabled:        true,
		TrustedSources: []string{"not-a-cidr"},
	})
	require.Error(t, err, "非法 CIDR 必须启动期失败")
	assert.Contains(t, err.Error(), "not-a-cidr")
}

func boolPtr(b bool) *bool { return &b }
