package pkg

import (
	"net/http"
	"time"

	"github.com/oekit/pkg/urlguard"
)

// SafeHTTPClient 返回带出站 SSRF 拨号防护的 *http.Client。
//
// 防护规则单源在 github.com/oekit/pkg/urlguard（层 1 URL 字面量校验 +
// 层 2 拨号层端点核对，闭合 DNS 重解析窗口）。
//
// transport 克隆自 http.DefaultTransport——保留代理（HTTP_PROXY/HTTPS_PROXY）、
// HTTP/2 与连接池等标准默认行为，只把拨号函数换成受防护的版本
// （直接用裸 &http.Transport{} 会丢掉代理与空闲连接复用）。
func SafeHTTPClient(timeout time.Duration) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = urlguard.SafeDialFunc(nil)
	return &http.Client{Timeout: timeout, Transport: t}
}
