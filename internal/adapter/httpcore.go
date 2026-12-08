package adapter

// 通道适配器共用的出站 HTTP 骨架：各适配器只负责"配置 → URL/payload"，
// 请求执行、响应读取、业务错误码解析在此收敛（此前每个适配器各抄了一份）。
//
// 传输纪律单源在 internal/infra：共享客户端（连接池）+ OutboundDialFunc
// 两阶段 SSRF + oekit/tracing httpotel 链路透传。本文件只做请求形态与
// 业务错误码语义；重试/熔断语义在 engine 层（不在此重复，防复合重试）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/oekit/pkg/httpjson"
	"github.com/oekit/tracing/httpotel"
	"github.com/yi-nology/octopus/internal/infra"
)

// sharedHttpClient 出站共享客户端（infra 单例：SSRF 拨号 + trace 透传）。
var sharedHttpClient = infra.OutboundHTTPClient()

// loopbackHTTPClient 仅供「用户显式配置为回环地址」的适配器使用（OneBot 等本地
// 协议端）。不挂 SSRF 拨号校验，但调用方必须先校验主机确为回环，防止变成任意
// 内网 POST 原语（同 OpenClaw gateway_url 的边界）。
var loopbackHTTPClient = &http.Client{
	Transport: httpotel.WrapTransport(http.DefaultTransport),
}

// isLoopbackURL 判断 URL 是否指向本机回环（localhost / 127.0.0.0/8 / ::1）。
// 仅接受字面量主机，不做 DNS 解析（避免 DNS rebinding 面）。
func isLoopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// maxAdapterResponseBytes 适配器响应体读取上限。IM/Webhook API 的正常响应是
// 小 JSON；异常/恶意端点刷屏时防内存放大（超出部分截断，ResponseBody 仅用于
// 日志与业务错误摘要，不参与协议解析的完整性保证）。
const maxAdapterResponseBytes = 8 << 20

// httpDo 执行一次出站 HTTP 并读完响应体（响应头丢弃版，兼容既有调用点）。
// err 仅网络层失败；statusCode/respBody 在收到响应时总是有效（含 4xx/5xx）——
// 状态码语义由调用方判定（engine.normalizeSendError 兜底 HTTP 层错误）。
func httpDo(ctx context.Context, method, url string, body []byte, headers map[string]string) (int, string, error) {
	statusCode, _, respBody, err := httpDoWithHeader(ctx, method, url, body, headers)
	return statusCode, respBody, err
}

// httpDoWithHeader 同 httpDo，额外返回响应头（限流退避建议 Retry-After 等
// 需要响应头语义的调用点使用）。请求执行收编 pkg/httpjson.DoRaw（pkg#697：
// 响应头随 RawResponse 透出）：限容读体 + Truncated 可观测 + drainBody 连接
// 复用与全矩阵同一份实现；err 仍只代表传输层失败。
func httpDoWithHeader(ctx context.Context, method, url string, body []byte, headers map[string]string) (int, http.Header, string, error) {
	return httpDoWithClient(ctx, sharedHttpClient, method, url, body, headers)
}

// httpDoWithClient 同 httpDoWithHeader，可指定 HTTP 客户端（loopback 例外路径）。
func httpDoWithClient(ctx context.Context, client *http.Client, method, url string, body []byte, headers map[string]string) (int, http.Header, string, error) {
	raw, err := httpjson.DoRaw(ctx, client, httpjson.Request{
		Method: method,
		URL:    url,
		Body:   body,
		Header: func(h http.Header) {
			for k, v := range headers {
				h.Set(k, v)
			}
		},
	}, maxAdapterResponseBytes)
	if err != nil {
		return 0, nil, "", sanitizeHTTPError(err)
	}
	return raw.StatusCode, raw.Header, string(raw.Body), nil
}

// sanitizeHTTPError 脱敏传输层错误里的 URL query/fragment：微信 token 获取把
// corpsecret/secret 放在 query，*url.Error 会带完整 URL——错误最终会进
// send_log.error_msg 与集中日志。保留 scheme/host/path（排障所需），丢掉
// query（凭证所在）。
func sanitizeHTTPError(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	u, perr := url.Parse(ue.URL)
	if perr != nil {
		return err
	}
	u.RawQuery = ""
	u.Fragment = ""
	return &url.Error{Op: ue.Op, URL: u.String(), Err: ue.Err}
}

// parseRetryAfterHeader 解析响应头 Retry-After（RFC 7231 delta-seconds 或
// HTTP-date），解析器单源在 oekit/pkg/httpjson（pkg v0.69.1 起为全矩阵规范
// 实现）。未携带/不可解析返回 0；过去时刻归一为 0（立即重试由调用方决定是否采纳）。
func parseRetryAfterHeader(h http.Header) time.Duration {
	if h == nil {
		return 0
	}
	d, ok := httpjson.ParseRetryAfter(h.Get("Retry-After"), time.Now())
	if !ok {
		return 0
	}
	return d
}

// jsonHeaders POST JSON 的标准请求头
var jsonHeaders = map[string]string{"Content-Type": "application/json"}

// bizCodes 业务错误码两族（errcode/errmsg 与 code/msg）的统一解析结构。
// encoding/json 键匹配不区分大小写，蓝信的 camelCase errCode/errMsg 同样命中。
type bizCodes struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Message string `json:"message"`
}

// err 业务错误码非 0 时返回 error，否则 nil
func (c *bizCodes) err(apiName string) error {
	msg := c.ErrMsg
	if msg == "" {
		msg = c.Msg
	}
	if msg == "" {
		msg = c.Message
	}
	switch {
	case c.ErrCode != 0:
		return fmt.Errorf("%s send error: %d %s", apiName, c.ErrCode, msg)
	case c.Code != 0:
		return fmt.Errorf("%s send error: %d %s", apiName, c.Code, msg)
	}
	return nil
}

// doPostJSON 统一出站 POST JSON：发送并填充 Duration/StatusCode/ResponseBody/
// RetryAfter。仅网络层错误置 result.Error；业务判定由调用方（checkBizCode 或
// 自定义检查）完成。
func doPostJSON(ctx context.Context, url string, payload []byte, start time.Time) *ChannelSendResult {
	return doHTTPPostWithHeaders(ctx, url, payload, jsonHeaders, start)
}

// doHTTPPostWithHeaders 同 doPostJSON，但允许调用方覆盖请求头（Authorization 等）。
func doHTTPPostWithHeaders(ctx context.Context, url string, payload []byte, headers map[string]string, start time.Time) *ChannelSendResult {
	return doHTTPPostWithHeadersUsing(ctx, sharedHttpClient, url, payload, headers, start)
}

// doHTTPPostWithHeadersUsing 同 doHTTPPostWithHeaders，可指定 HTTP 客户端（回环例外路径）。
func doHTTPPostWithHeadersUsing(ctx context.Context, client *http.Client, url string, payload []byte, headers map[string]string, start time.Time) *ChannelSendResult {
	result := &ChannelSendResult{}
	statusCode, respHeaders, respBody, err := httpDoWithClient(ctx, client, http.MethodPost, url, payload, headers)

	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	result.Error = err
	return result
}

// checkBizCode 解析响应体的业务错误码（errcode/code 两族），非 0 时返回 error。
// 非 JSON 响应体视为无业务错误（HTTP 状态兜底在 engine.normalizeSendError）。
func checkBizCode(respBody, apiName string) error {
	var codes bizCodes
	if json.Unmarshal([]byte(respBody), &codes) != nil {
		return nil
	}
	return codes.err(apiName)
}

// tokenResponse 企微/钉钉/微信公众号 access_token 响应（errcode 族）
type tokenResponse struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
}

// parseTokenResponse 解析 token 响应：errcode 非 0 或 access_token 为空均为失败
func parseTokenResponse(bodyBytes []byte) (string, error) {
	var resp tokenResponse
	if err := json.Unmarshal(bodyBytes, &resp); err != nil {
		return "", fmt.Errorf("parse access_token response failed: %w", err)
	}
	if resp.ErrCode != 0 {
		return "", fmt.Errorf("get access_token error: %d %s", resp.ErrCode, resp.ErrMsg)
	}
	return resp.AccessToken, nil
}

// fetchTokenGET 以 GET 获取 access_token（企微应用/微信公众号）
func fetchTokenGET(ctx context.Context, url string) (string, error) {
	_, body, err := httpDo(ctx, http.MethodGet, url, nil, nil)
	if err != nil {
		return "", fmt.Errorf("get access_token failed: %w", err)
	}
	return parseTokenResponse([]byte(body))
}

// fetchTokenPOST 以 POST JSON 获取 access_token（钉钉工作通知）
func fetchTokenPOST(ctx context.Context, url string, body map[string]string) (string, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("get access_token failed: %w", err)
	}
	_, respBody, err := httpDo(ctx, http.MethodPost, url, payload, jsonHeaders)
	if err != nil {
		return "", fmt.Errorf("get access_token failed: %w", err)
	}
	return parseTokenResponse([]byte(respBody))
}
