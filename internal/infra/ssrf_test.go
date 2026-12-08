package infra

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/oekit/pkg/urlguard"
)

// TestOutboundGuard_BlocksPrivateByDefault 钉住缺省策略：私网/loopback/约定域名
// 在 URL 层被拒（生产出站默认不放行内网）。
func TestOutboundGuard_BlocksPrivateByDefault(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1:8080/hook",
		"http://10.1.2.3/x",
		"http://192.168.1.1/x",
		"http://172.16.0.9/x",
		"http://169.254.169.254/latest/meta-data/", // 云元数据
		"https://svc.internal/x",
		"https://host.local/x",
	}
	for _, u := range blocked {
		if err := OutboundGuard().CheckURL(u); err == nil {
			t.Errorf("缺省防护器应拒绝 %q", u)
		}
	}
	allowed := []string{"https://api.example.com/hook", "https://example.org/x"}
	for _, u := range allowed {
		if err := OutboundGuard().CheckURL(u); err != nil {
			t.Errorf("缺省防护器应放行 %q：%v", u, err)
		}
	}
}

// TestSetOutboundGuardForTest_SwapAndRestore 钉住测试替身：替换后立即生效，
// 还原后回到缺省策略。
func TestSetOutboundGuardForTest_SwapAndRestore(t *testing.T) {
	permissive, err := urlguard.New(urlguard.WithAllowPrivate())
	if err != nil {
		t.Fatal(err)
	}
	restore := SetOutboundGuardForTest(permissive)
	if err := OutboundGuard().CheckURL("http://127.0.0.1:8080/hook"); err != nil {
		t.Fatalf("替换后应放行 loopback：%v", err)
	}
	restore()
	if err := OutboundGuard().CheckURL("http://127.0.0.1:8080/hook"); err == nil {
		t.Fatal("还原后应恢复缺省阻断")
	}
}

// TestOutboundDialFunc_ResolvesCurrentGuard 钉住拨号层的**动态**解析：
// OutboundDialFunc 每次拨号取当前防护器——若在构造期把拨号函数绑死，
// 替换防护器对已构造的客户端不生效（测试替身静默失效）。
func TestOutboundDialFunc_ResolvesCurrentGuard(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 缺省：loopback 被拨号层拒绝
	if _, err := OutboundDialFunc(ctx, "tcp", ln.Addr().String()); err == nil {
		t.Fatal("缺省拨号应拒绝 loopback")
	}

	// 放行内网后，同一个（稳定的）拨号函数值应立即可用
	permissive, err := urlguard.New(urlguard.WithAllowPrivate())
	if err != nil {
		t.Fatal(err)
	}
	restore := SetOutboundGuardForTest(permissive)
	defer restore()

	conn, err := OutboundDialFunc(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("放行后拨号应成功：%v", err)
	}
	_ = conn.Close()
}

// TestConfigureOutboundGuard_CIDRExemption 钉住网段豁免：只放行声明的网段，
// 其余私网照旧阻断。
func TestConfigureOutboundGuard_CIDRExemption(t *testing.T) {
	defer func() { _ = ConfigureOutboundGuard(false, nil, nil) }()

	if err := ConfigureOutboundGuard(false, []string{"127.0.0.0/8"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := OutboundGuard().CheckURL("http://127.0.0.1:8080/hook"); err != nil {
		t.Fatalf("豁免网段应放行：%v", err)
	}
	if err := OutboundGuard().CheckURL("http://10.1.2.3/x"); err == nil {
		t.Fatal("未豁免的私网仍应阻断")
	}
}

// TestConfigureOutboundGuard_DomainExemption 钉住域名豁免（等于或点分后缀命中）。
func TestConfigureOutboundGuard_DomainExemption(t *testing.T) {
	defer func() { _ = ConfigureOutboundGuard(false, nil, nil) }()

	if err := ConfigureOutboundGuard(false, nil, []string{"hooks.corp.example"}); err != nil {
		t.Fatal(err)
	}
	if err := OutboundGuard().CheckURL("https://hooks.corp.example/hook"); err != nil {
		t.Fatalf("豁免域名应放行：%v", err)
	}
	if err := OutboundGuard().CheckURL("https://api.hooks.corp.example/hook"); err != nil {
		t.Fatalf("豁免域名的子域应放行：%v", err)
	}
	if err := OutboundGuard().CheckURL("https://host.local/x"); err == nil {
		t.Fatal("未豁免的约定域名仍应阻断（域名豁免不牵连其它判定）")
	}
}

// TestConfigureOutboundGuard_AllowPrivate 钉住 allow_private：全放行内网（可信环境口径）。
func TestConfigureOutboundGuard_AllowPrivate(t *testing.T) {
	defer func() { _ = ConfigureOutboundGuard(false, nil, nil) }()

	if err := ConfigureOutboundGuard(true, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"http://127.0.0.1:8080/hook", "http://10.1.2.3/x", "https://host.local/x"} {
		if err := OutboundGuard().CheckURL(u); err != nil {
			t.Errorf("allow_private 应放行 %q：%v", u, err)
		}
	}
}

// TestConfigureOutboundGuard_InvalidCIDRFailsFast 非法网段文法拒绝启动式报错，
// 且现有防护器保持不变（不带病替换）。
func TestConfigureOutboundGuard_InvalidCIDRFailsFast(t *testing.T) {
	defer func() { _ = ConfigureOutboundGuard(false, nil, nil) }()

	if err := ConfigureOutboundGuard(false, []string{"10.20.0.0/16"}, nil); err != nil {
		t.Fatal(err)
	}
	err := ConfigureOutboundGuard(false, []string{"not-a-cidr"}, nil)
	if err == nil {
		t.Fatal("非法 CIDR 应报错")
	}
	if cerr := OutboundGuard().CheckURL("http://127.0.0.1/x"); cerr == nil {
		t.Fatal("报错后应保持上一份（豁免 10.20 网段）的防护器——127 仍被阻断")
	}
}
