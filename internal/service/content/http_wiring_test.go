package content

// Http 数据源抓取接线测试：GET/POST 形态、参数拼装、自定义头、
// SSRF 拦截与响应归一化（HTML 拒绝/空响应/JSON 转义）。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oekit/pkg/urlguard"

	"github.com/zy84338719/octopus/internal/infra"
)

func allowPrivateGuard(t *testing.T) {
	t.Helper()
	g, err := urlguard.New(urlguard.WithAllowPrivate())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(infra.SetOutboundGuardForTest(g))
}

// SSRF 缺省拦截 loopback（默认防护器下，Http 对 127.0.0.1 目标拒绝）
func TestHttpBlockedPrivate(t *testing.T) {
	got := Http(map[string]interface{}{"url": "http://127.0.0.1:1/x"})
	if !strings.Contains(got, "不允许请求内网或受保护地址") {
		t.Fatalf("应拦截内网地址: %q", got)
	}
}

func TestHttpGetWithParams(t *testing.T) {
	var gotMethod, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"n":1}`))
	}))
	defer srv.Close()
	allowPrivateGuard(t)

	got := Http(map[string]interface{}{
		"url":         srv.URL + "/api",
		"http_method": "GET",
		"params":      map[string]string{"city": "北京", "lang": "zh"},
	})
	// 响应 JSON 的双引号被转义（模板注入防护），断言关键子串与无错误前缀
	if !strings.Contains(got, "ok") || !strings.Contains(got, "true") || strings.HasPrefix(got, "错误") {
		t.Fatalf("响应应透传: %q", got)
	}
	if gotMethod != "GET" || !strings.Contains(gotQuery, "city=") || !strings.Contains(gotQuery, "lang=zh") {
		t.Fatalf("method=%s query=%s", gotMethod, gotQuery)
	}
}

func TestHttpPostBodyAndHeaders(t *testing.T) {
	var gotMethod, gotBody, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotMethod = r.Method
		gotBody = string(buf[:n])
		gotHeader = r.Header.Get("X-Token")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[1,2]`))
	}))
	defer srv.Close()
	allowPrivateGuard(t)

	got := Http(map[string]interface{}{
		"url":         srv.URL,
		"http_method": "POST",
		"headers":     map[string]string{"X-Token": "abc"},
		"body":        "raw-string-body",
	})
	if strings.HasPrefix(got, "错误") {
		t.Fatalf("POST 应成功: %q", got)
	}
	if gotMethod != "POST" || gotBody != "raw-string-body" || gotHeader != "abc" {
		t.Fatalf("method=%s body=%q header=%q", gotMethod, gotBody, gotHeader)
	}
}

func TestHttpRejectsHtmlAndEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>hi</html>"))
	}))
	defer srv.Close()
	allowPrivateGuard(t)

	got := Http(map[string]interface{}{"url": srv.URL, "http_method": "GET"})
	if !strings.Contains(got, "HTML 页面") {
		t.Fatalf("HTML 响应应拒绝: %q", got)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer empty.Close()
	got2 := Http(map[string]interface{}{"url": empty.URL, "http_method": "GET"})
	if !strings.Contains(got2, "空响应") {
		t.Fatalf("空响应应拒绝: %q", got2)
	}
}
