package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/oekit/pkg/httpjson"
	"github.com/oekit/tracing/httpotel"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// OpenClawAdapter OpenClaw AI 助理网关通道：把通知交给本机 OpenClaw
// （原 Clawdbot）网关，由其 agent 处理并投递到已接入的聊天渠道（微信/飞书/蓝信等）。
// 网关契约：POST {gateway_url}/hooks/agent（Bearer hook_token 认证），
// 200 表示 agent 已受理（投递结果由 agent 会话负责，非本通道同步语义）。
//
// openclawHTTPClient 不挂 urlguard 拨号校验（本机 loopback 端点），因此
// gateway_url 必须是回环地址——该字段经通道 CRUD 由普通用户可写，不限制就会
// 变成任意内网 POST 的 SSRF 原语（169.254.169.254 / 内部服务）。
var openclawHTTPClient = &http.Client{
	Transport: httpotel.WrapTransport(http.DefaultTransport),
}

// validateOpenClawGateway 只允许 http(s) + 回环主机（localhost/127.0.0.0/8/::1）。
// 不允许域名解析到回环（避免 DNS rebinding 面），也不允许私网/公网地址。
func validateOpenClawGateway(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("gateway_url 不合法: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("gateway_url 只支持 http/https，收到 %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("gateway_url 缺少主机名")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("openclaw gateway_url 只允许本机回环地址（127.0.0.1 / ::1 / localhost），收到 %q", host)
	}
	return nil
}

type OpenClawAdapter struct{}

func NewOpenClawAdapter() *OpenClawAdapter { return &OpenClawAdapter{} }

func (a *OpenClawAdapter) Type() string { return "openclaw" }

func (a *OpenClawAdapter) ValidateConfig(config map[string]interface{}) error {
	if v, _ := config["hook_token"].(string); v == "" {
		return fmt.Errorf("hook_token is required")
	}
	if raw, _ := config["gateway_url"].(string); raw != "" {
		if err := validateOpenClawGateway(raw); err != nil {
			return err
		}
	}
	return nil
}

type openclawHookResp struct {
	OK    bool   `json:"ok"`
	RunID string `json:"runId"`
	Error string `json:"error"`
}

func (a *OpenClawAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	gatewayURL := strings.TrimRight(cfg.GatewayUrl, "/")
	if gatewayURL == "" {
		gatewayURL = "http://127.0.0.1:18789"
	}
	// 双保险：ValidateConfig 在保存期拦截，这里挡住历史通道/绕过 CRUD 的配置。
	if err := validateOpenClawGateway(gatewayURL); err != nil {
		result.Error = err
		return result, err
	}

	payload := map[string]interface{}{
		"message": content,
	}
	if cfg.AgentKey != "" {
		payload["agentId"] = cfg.AgentKey
	}
	if cfg.SessionKey != "" {
		payload["sessionKey"] = cfg.SessionKey
	}
	payloadBytes, _ := json.Marshal(payload)

	// 受理超时从紧：网关 15s 内完成 admission，超时视为失败（zeus task 重试机制接管）
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, doErr := httpjson.DoRaw(sendCtx, openclawHTTPClient, httpjson.Request{
		Method: http.MethodPost,
		URL:    gatewayURL + "/hooks/agent",
		Body:   payloadBytes,
		Header: func(h http.Header) {
			h.Set("Content-Type", "application/json")
			h.Set("Authorization", "Bearer "+cfg.HookToken)
		},
	}, maxAdapterResponseBytes)
	if doErr != nil {
		result.Error = doErr
		return result, doErr
	}

	result.Duration = time.Since(start).Milliseconds()
	result.StatusCode = raw.StatusCode
	result.ResponseBody = string(raw.Body)
	result.RetryAfter = parseRetryAfterHeader(raw.Header)

	var hookResp openclawHookResp
	if json.Unmarshal(raw.Body, &hookResp) == nil && !hookResp.OK {
		result.Error = fmt.Errorf("openclaw hook error: %s", hookResp.Error)
		return result, result.Error
	}
	if raw.StatusCode >= 400 {
		result.Error = fmt.Errorf("openclaw gateway http %d", raw.StatusCode)
		return result, result.Error
	}
	return result, nil
}

// TestConfig 实现 ConfigTester
func (a *OpenClawAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.HookToken == "" {
		return false, "Hook Token 为空"
	}
	gw := cfg.GatewayUrl
	if gw == "" {
		gw = "http://127.0.0.1:18789"
	}
	return true, "OpenClaw 网关: " + gw
}
