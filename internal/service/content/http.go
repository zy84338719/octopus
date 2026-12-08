package content

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/oekit/pkg/httpjson"
	"github.com/zy84338719/octopus/internal/infra"
)

// httpFetchTimeout 数据源 HTTP 抓取的总超时（无调用方 ctx 收口，防悬挂）
const httpFetchTimeout = 30 * time.Second

// maxFetchResponseBytes 数据源响应体读取上限（JSON 数据源正常远小于此；
// 异常端点刷屏时防内存放大，超出部分截断后按 JSON 解析失败处理）。
const maxFetchResponseBytes = 8 << 20

// sharedHTTP 数据源出站客户端：与适配器共享 infra 单例（SSRF 两阶段拨号 +
// httpotel 链路透传），连接池同一份。
var sharedHTTP = infra.OutboundHTTPClient()

func Http(data interface{}) string {
	d := Data{}
	b, _ := json.Marshal(data)
	_ = json.Unmarshal(b, &d)

	if d.Url == "" {
		return "错误: 请求地址不能为空"
	}
	if err := infra.OutboundGuard().CheckURL(d.Url); err != nil {
		return "错误: 不允许请求内网或受保护地址"
	}

	reqURL, err := buildFetchURL(d.Url, d.Params)
	if err != nil {
		return fmt.Sprintf("错误: 请求地址不合法: %v", err)
	}
	bodyBytes, err := encodeFetchBody(d.Body)
	if err != nil {
		return fmt.Sprintf("错误: 请求体无法序列化: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), httpFetchTimeout)
	defer cancel()

	method := http.MethodPost
	if strings.EqualFold(d.HttpMethod, "GET") {
		method = http.MethodGet
	} else if !strings.EqualFold(d.HttpMethod, "POST") {
		return fmt.Sprintf("错误: 不支持的 HTTP 方法 %q，请使用 GET 或 POST", d.HttpMethod)
	}

	// 请求执行收编 pkg/httpjson.DoRaw（pkg#697 起响应头随 RawResponse 透出）：
	// 限容读体 + Truncated 可观测 + drainBody 连接复用与全矩阵同一份实现。
	raw, err := httpjson.DoRaw(ctx, sharedHTTP, httpjson.Request{
		Method: method,
		URL:    reqURL,
		Body:   bodyBytes,
		Header: func(h http.Header) {
			for k, v := range d.Headers {
				h.Set(k, v)
			}
		},
	}, maxFetchResponseBytes)
	if err != nil {
		return httpFetchErrMessage(err)
	}
	return httpFetchRespBody(raw.Header.Get("Content-Type"), raw.Body)
}

// buildFetchURL 组装带查询参数的目标 URL
func buildFetchURL(raw string, params map[string]string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if len(params) > 0 {
		q := u.Query()
		for k, v := range params {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

// encodeFetchBody 编码请求体：字符串/[]byte 原样透传，其余按 JSON 序列化
// （与原 req.SetBody 对 interface{} 的语义一致）。
func encodeFetchBody(body interface{}) ([]byte, error) {
	switch b := body.(type) {
	case nil:
		return nil, nil
	case string:
		return []byte(b), nil
	case []byte:
		return b, nil
	default:
		return json.Marshal(b)
	}
}

// httpFetchRespBody 响应统一处理：拒绝 HTML 页面、拒绝空响应，JSON 解析后
// 序列化并转义双引号返回（供模板变量注入）。
func httpFetchRespBody(contentType string, body []byte) string {
	if strings.Contains(contentType, "text/html") {
		return fmt.Sprintf("错误: 目标地址返回了 HTML 页面，请检查 URL 是否正确（Content-Type: %s）", contentType)
	}
	if len(body) == 0 {
		return "错误: 收到空响应"
	}
	var raw interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return httpFetchErrMessage(err)
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return fmt.Sprintf("错误: 响应内容无法序列化为 JSON: %v", err)
	}
	return strings.ReplaceAll(string(out), "\"", "\\\"")
}

// httpFetchErrMessage 请求失败按常见形态给出可读提示
func httpFetchErrMessage(err error) string {
	errMsg := err.Error()
	if strings.Contains(errMsg, "EOF") || strings.Contains(errMsg, "unexpected end") {
		return "错误: 响应内容为空或不完整，请检查目标服务是否正常"
	}
	if strings.Contains(errMsg, "invalid character '<'") {
		return "错误: 目标地址返回了 HTML 页面而非 JSON，请检查 URL 是否正确"
	}
	return fmt.Sprintf("HTTP 请求失败: %v", err)
}

type Data struct {
	Url        string            `json:"url"`
	Headers    map[string]string `json:"headers"`
	Params     map[string]string `json:"params"`
	Body       interface{}       `json:"body"`
	HttpMethod string            `json:"http_method"`
}
