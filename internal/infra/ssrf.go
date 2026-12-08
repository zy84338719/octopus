package infra

// ssrf.go —— 出站 SSRF 防护器（进程级单例）。
//
// 原语来自 github.com/oekit/pkg/urlguard（两层防护）：
//   - 层 1 CheckURL：URL 字面量校验——私网/loopback/链路本地（含云元数据
//     169.254.169.254）/CGNAT/ULA/.internal/.local/localhost 约定域名、
//     非 http(s) scheme 一律拒绝；
//   - 层 2 DialFunc：拨号层包装——解析出的每个 IP 先过预检，建连成功后再核对
//     实际 RemoteAddr，闭合 DNS 重解析窗口（TOCTOU）。
//
// Guard 构造后只读、可并发共享——进程内单例：出站路径每次调用都做判定，
// 重建实例（含 scheme 白名单表）不划算。

import (
	"context"
	"net"
	"sync/atomic"

	"github.com/oekit/pkg/urlguard"
)

// guardSet 出站防护器与其拨号函数的绑定对：拨号函数与 Guard 一一对应，
// 替换防护器时两者同步替换。
type guardSet struct {
	guard *urlguard.Guard
	dial  urlguard.DialFunc
}

// outbound 当前出站防护器（原子读写：测试可临时替换，生产只读）。
var outbound atomic.Pointer[guardSet]

func init() {
	outbound.Store(newGuardSet(mustOutboundGuard()))
}

// newGuardSet 绑定防护器与其拨号函数。
func newGuardSet(g *urlguard.Guard) *guardSet {
	return &guardSet{guard: g, dial: g.DialFunc(nil)}
}

// OutboundGuard 返回出站 SSRF 防护器。
func OutboundGuard() *urlguard.Guard { return outbound.Load().guard }

// OutboundDialFunc 出站拨号函数：每次拨号取**当前**防护器。
//
// 形态是稳定函数值（可直接挂 http.Transport.DialContext / req.SetDial），
// 内部再解析当前防护器——防护器被替换时立即生效。若在构造期把 Guard.DialFunc
// 的返回值绑死（如 req.C().SetDial(guard.DialFunc(nil))），替换防护器对已构造
// 的客户端不生效，测试替身会静默失效。
func OutboundDialFunc(ctx context.Context, network, addr string) (net.Conn, error) {
	return outbound.Load().dial(ctx, network, addr)
}

// ConfigureOutboundGuard 按配置构造并启用出站防护器（启动期装配，热更需重启）。
// 豁免口径见 config.OutboundConfig：allow_private 全放行内网（仅限可信环境），
// allow_cidrs/allow_domains 显式豁免网段与域名（等于或点分后缀命中）。
// CIDR 文法非法返回错误——fail-fast，调用方应拒绝启动，不带病运行。
func ConfigureOutboundGuard(allowPrivate bool, allowCIDRs, allowDomains []string) error {
	opts := make([]urlguard.GuardOption, 0, 3)
	if allowPrivate {
		opts = append(opts, urlguard.WithAllowPrivate())
	}
	if len(allowCIDRs) > 0 {
		opts = append(opts, urlguard.WithAllowCIDRs(allowCIDRs...))
	}
	if len(allowDomains) > 0 {
		opts = append(opts, urlguard.WithAllowDomains(allowDomains...))
	}
	g, err := urlguard.New(opts...)
	if err != nil {
		return err
	}
	outbound.Store(newGuardSet(g))
	return nil
}

// SetOutboundGuardForTest 临时替换出站防护器，返回还原函数。
//
// 仅供测试使用：集成测试要向本机 httptest 目标发请求，而 httptest 固定监听
// 127.0.0.1（loopback，缺省阻断），需要放行内网。生产代码不得调用。
func SetOutboundGuardForTest(g *urlguard.Guard) func() {
	prev := outbound.Swap(newGuardSet(g))
	return func() { outbound.Store(prev) }
}

// mustOutboundGuard 构造缺省防护器。urlguard.New 只在 CIDR/白名单文法非法时
// 失败，缺省构造不会走到——真失败说明库侧常量坏了，直接 panic 比带病运行好。
func mustOutboundGuard() *urlguard.Guard {
	g, err := urlguard.New()
	if err != nil {
		panic("infra: outbound urlguard init failed: " + err.Error())
	}
	return g
}
