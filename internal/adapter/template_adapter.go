package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"text/template"
	"time"

	"github.com/zy84338719/octopus/pkg/templateutil"
)

// maxTemplateLength 单个模板内容最大字节数（防止超大模板 DoS）
const maxTemplateLength = 10000

func validateTemplate(name, content string) (*template.Template, error) {
	if len(content) > maxTemplateLength {
		return nil, fmt.Errorf("template [%s] too large: %d bytes (max %d)", name, len(content), maxTemplateLength)
	}
	return template.New(name).Funcs(templateutil.SafeFuncMap).Parse(content)
}

// BotTypeView 平台类型视图（库化边界）：TemplateAdapter 消费的最小契约。
// models.BotType 提供同名前缀 getter 实现本接口，octopus 调用方零适配。
type BotTypeView interface {
	GetName() string
	GetType() uint
	GetPayloadTemplates() string
	GetDefaultHeaders() string
	GetHttpMethod() string
	GetSignatureMethod() string
}

type TemplateAdapter struct {
	botType   BotTypeView
	templates map[string]*template.Template
}

// NewTemplateAdapter 解析 PayloadTemplates 并编译模板
func NewTemplateAdapter(bt BotTypeView) (*TemplateAdapter, error) {
	ta := &TemplateAdapter{
		botType:   bt,
		templates: make(map[string]*template.Template),
	}

	if bt.GetPayloadTemplates() == "" {
		return ta, nil
	}

	// PayloadTemplates 是 {"text": "...", "markdown": "..."} 格式的 JSON
	var rawTemplates map[string]string
	if err := json.Unmarshal([]byte(bt.GetPayloadTemplates()), &rawTemplates); err != nil {
		return nil, fmt.Errorf("parse payload_templates for bot_type %s: %w", bt.GetName(), err)
	}

	for msgTypeKey, tmplStr := range rawTemplates {
		tmpl, err := validateTemplate(msgTypeKey, tmplStr)
		if err != nil {
			return nil, fmt.Errorf("compile template [%s] for bot_type %s: %w", msgTypeKey, bt.GetName(), err)
		}
		ta.templates[msgTypeKey] = tmpl
	}

	return ta, nil
}

// Name 返回适配器名称
func (a *TemplateAdapter) Name() string {
	if a.botType == nil {
		return "unknown"
	}
	return strings.ToLower(a.botType.GetName())
}

// BuildPayload 根据消息内容、类型、额外参数渲染 payload
func (a *TemplateAdapter) BuildPayload(content string, msgType MsgType, extra map[string]interface{}) ([]byte, error) {
	// 构建渲染上下文：extra 的值作为额外变量，但不覆盖 content（已是完整渲染结果）
	data := map[string]interface{}{
		"content": content,
		"title":   "消息通知",
	}
	for k, v := range extra {
		if k == "content" {
			continue
		}
		data[k] = v
	}

	// 查找对应 msgType 的模板，找不到则降级到 text
	key := string(msgType)
	tmpl, ok := a.templates[key]
	if !ok {
		tmpl, ok = a.templates["text"]
		if !ok {
			// 无模板时返回默认 JSON
			return json.Marshal(map[string]string{"content": content})
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("render template [%s]: %w", key, err)
	}

	return buf.Bytes(), nil
}

type SendResult struct {
	StatusCode   int
	ResponseBody string
	// RetryAfter 响应头 Retry-After 解析值（0 = 未提供），engine 退避建议消费
	RetryAfter   time.Duration
	FinalURL     string
	FinalPayload []byte
}

func (a *TemplateAdapter) SendWithDetail(ctx context.Context, webhookUrl string, payload []byte, secCfg *SecurityConfig) (*SendResult, error) {
	httpMethod := "POST"
	sigMethod := ""
	if a.botType != nil {
		if m := a.botType.GetHttpMethod(); m != "" {
			httpMethod = strings.ToUpper(m)
		}
		sigMethod = a.botType.GetSignatureMethod()
	}

	adapterName := a.Name()
	log.CtxInfof(ctx, "[SendWithDetail] 开始发送, adapter=%s, method=%s, signMethod=%s, payloadSize=%d",
		adapterName, httpMethod, sigMethod, len(payload))

	finalUrl, sigHeaders, bodyPatch, err := SignRequest(sigMethod, webhookUrl, payload, secCfg)
	if err != nil {
		return &SendResult{FinalURL: webhookUrl, FinalPayload: payload}, fmt.Errorf("sign request: %w", err)
	}
	payload = mergeBodyPatch(ctx, payload, bodyPatch)
	headers := a.buildRequestHeaders(sigHeaders)

	result := &SendResult{
		FinalURL:     finalUrl,
		FinalPayload: payload,
	}

	method := http.MethodPost
	if strings.EqualFold(httpMethod, "GET") {
		method = http.MethodGet
	}
	statusCode, respHeaders, respBody, doErr := httpDoWithHeader(ctx, method, finalUrl, payload, headers)
	result.StatusCode = statusCode
	result.ResponseBody = respBody
	result.RetryAfter = parseRetryAfterHeader(respHeaders)
	log.CtxInfof(ctx, "[SendWithDetail] HTTP响应: adapter=%s, status=%d, bodySize=%d",
		adapterName, result.StatusCode, len(result.ResponseBody))

	if doErr != nil {
		log.CtxErrorf(ctx, "[SendWithDetail] 发送失败: adapter=%s, err=%v", adapterName, doErr)
		return result, doErr
	}

	// HTTP 层失败：多数 IM 平台用 4xx/5xx 表达限流/鉴权/服务端错误，必须视为发送失败
	if result.StatusCode >= 400 {
		log.CtxErrorf(ctx, "[SendWithDetail] HTTP错误: adapter=%s, status=%d, body=%s",
			adapterName, result.StatusCode, result.ResponseBody)
		return result, fmt.Errorf("http status %d", result.StatusCode)
	}

	if bizErr := checkBizCode(result.ResponseBody, adapterName); bizErr != nil {
		log.CtxErrorf(ctx, "[SendWithDetail] 业务层错误: adapter=%s, err=%v", adapterName, bizErr)
		return result, bizErr
	}

	log.CtxInfof(ctx, "[SendWithDetail] 发送成功: adapter=%s", adapterName)
	return result, nil
}

// mergeBodyPatch 把签名产出的 bodyPatch 合入 payload：
// payload 是 JSON 对象时按字段覆盖；否则尝试 RawMessage 级透传合并（不破坏原结构）。
func mergeBodyPatch(ctx context.Context, payload []byte, patch map[string]interface{}) []byte {
	if len(patch) == 0 {
		return payload
	}
	var bodyMap map[string]interface{}
	if jsonErr := json.Unmarshal(payload, &bodyMap); jsonErr == nil {
		for k, v := range patch {
			bodyMap[k] = v
		}
		if merged, mergeErr := json.Marshal(bodyMap); mergeErr == nil {
			return merged
		}
		return payload
	}
	log.CtxWarnf(ctx, "[SendWithDetail] payload is not valid JSON for bodyPatch merge, attempting raw injection")
	var raw map[string]json.RawMessage
	if jsonErr := json.Unmarshal(payload, &raw); jsonErr != nil {
		return payload
	}
	patchBytes, _ := json.Marshal(patch)
	var patchMap map[string]json.RawMessage
	json.Unmarshal(patchBytes, &patchMap)
	for k, v := range patchMap {
		raw[k] = v
	}
	if merged, err := json.Marshal(raw); err == nil {
		return merged
	}
	return payload
}

// buildRequestHeaders 组装请求头：Content-Type 默认值 → bot_type 默认头覆盖 → 签名头最优先
func (a *TemplateAdapter) buildRequestHeaders(sigHeaders map[string]string) map[string]string {
	headers := map[string]string{
		"Content-Type": "application/json",
	}
	if a.botType != nil && a.botType.GetDefaultHeaders() != "" {
		var dh map[string]string
		if jsonErr := json.Unmarshal([]byte(a.botType.GetDefaultHeaders()), &dh); jsonErr == nil {
			for k, v := range dh {
				headers[k] = v
			}
		}
	}
	for k, v := range sigHeaders {
		headers[k] = v
	}
	return headers
}

// GetBotType 返回关联的平台类型视图
func (a *TemplateAdapter) GetBotType() BotTypeView {
	return a.botType
}
