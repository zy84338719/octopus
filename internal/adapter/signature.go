package adapter

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/oekit/pkg/encoding"
)

var log = logx.NewSlogLogger("octopus")

// DingTalkSign 钉钉加签：HMAC-SHA256(key=secret, timestamp+"\n"+secret) → base64。
// SignRequest(hmac_sha256_query) 与 DingTalkBotAdapter 共用同一算法。
func DingTalkSign(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "\n" + secret))
	return encoding.Base64Encode(string(mac.Sum(nil)))
}

// FeishuSign 飞书加签：HMAC-SHA256(key=timestamp+"\n"+secret, 消息体为空) → base64。
// SignRequest(feishu_sign_body) 与 FeishuBotAdapter 共用同一算法。
func FeishuSign(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(timestamp+"\n"+secret))
	// 注意：不调用 mac.Write，HMAC 消息体为空（与飞书官方示例一致）
	return encoding.Base64Encode(string(mac.Sum(nil)))
}

// SecurityConfig 安全配置
type SecurityConfig struct {
	SignSecret  string   `json:"sign_secret"`
	Keywords    []string `json:"keywords"`
	IPWhitelist []string `json:"ip_whitelist"`
	Token       string   `json:"token"`
}

// SignRequest 根据签名方法对请求进行加签
// 支持: none, hmac_sha256_query(钉钉), hmac_sha256_header(飞书), lanxin_sign_body(蓝信), token_header(Bearer Token), keyword_check(钉钉关键词)
// bodyPatch：需要合并注入到请求 Body JSON 的字段（蓝信模式下包含 sign 和 timestamp）
func SignRequest(method string, webhookUrl string, payload []byte, config *SecurityConfig) (finalUrl string, finalHeaders map[string]string, bodyPatch map[string]interface{}, err error) {
	finalUrl = webhookUrl
	finalHeaders = make(map[string]string)
	bodyPatch = nil

	if config == nil {
		config = &SecurityConfig{}
	}

	log.Infof("[Sign] 使用加签方式: method=%s", method)

	switch method {
	case "hmac_sha256_query":
		// 钉钉模式：timestamp + "\n" + secret 做 HMAC-SHA256，base64 后 URL encode，追加到 URL
		timestamp := fmt.Sprintf("%d", time.Now().UnixMilli())
		sign := DingTalkSign(timestamp, config.SignSecret)
		encodedSign := url.QueryEscape(sign)
		separator := "&"
		if !strings.Contains(finalUrl, "?") {
			separator = "?"
		}
		finalUrl = finalUrl + separator + "timestamp=" + timestamp + "&sign=" + encodedSign

	case "hmac_sha256_header":
		// 飞书旧模式（保留兼容，已废弃）：timestamp + "\n" + secret 做 HMAC-SHA256，放入 Header
		timestamp := fmt.Sprintf("%d", time.Now().Unix())
		sign := DingTalkSign(timestamp, config.SignSecret)
		finalHeaders["X-Lark-Request-Timestamp"] = timestamp
		finalHeaders["X-Lark-Signature"] = sign

	case "feishu_sign_body":
		// 飞书正确模式：sign 和 timestamp 注入到请求 Body JSON 中
		timestamp := fmt.Sprintf("%d", time.Now().Unix())
		sign := FeishuSign(timestamp, config.SignSecret)
		bodyPatch = map[string]interface{}{
			"timestamp": timestamp,
			"sign":      sign,
		}

	case "lanxin_sign_body":
		// 蓝信模式：stringToSign = timestamp + "@" + secret，HMAC-SHA256 key 是 stringToSign
		// 消息体为空（官方示例无 h.Write 调用），sign 和 timestamp 注入到请求 Body 中
		timestamp := fmt.Sprintf("%d", time.Now().Unix())
		stringToSign := fmt.Sprintf("%s@%s", timestamp, config.SignSecret)
		h := hmac.New(sha256.New, []byte(stringToSign))
		// 注意：不调用 h.Write，HMAC 消息体为空（与蓝信官方 Go 示例一致）
		sign := encoding.Base64Encode(string(h.Sum(nil)))
		bodyPatch = map[string]interface{}{
			"sign":      sign,
			"timestamp": timestamp,
		}

	case "token_header":
		// Bearer Token 模式
		finalHeaders["Authorization"] = "Bearer " + config.Token

	case "keyword_check":
		// 关键词检查：验证 payload 中包含至少一个关键词
		if len(config.Keywords) > 0 {
			payloadStr := string(payload)
			matched := false
			for _, kw := range config.Keywords {
				if kw != "" && strings.Contains(payloadStr, kw) {
					matched = true
					break
				}
			}
			if !matched {
				return finalUrl, finalHeaders, nil, fmt.Errorf("keyword_check: payload does not contain any required keyword")
			}
		}

	default:
		// none 或空：不加签，原样返回
	}

	log.Infof("[Sign] 加签完成: method=%s", method)
	return finalUrl, finalHeaders, bodyPatch, nil
}
