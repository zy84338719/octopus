package dto

import (
	"net/url"

	"github.com/oekit/pkg/stringx"

	"github.com/zy84338719/octopus/internal/models"
)

func sanitizeWebhookURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	sensitiveKeys := []string{"access_token", "token", "key", "secret", "apikey", "api_key"}
	for _, k := range sensitiveKeys {
		if q.Get(k) != "" {
			q.Set(k, "***")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func FromSendLog(log *models.SendLog) *SendLogResponse {
	if log == nil {
		return nil
	}
	return &SendLogResponse{
		ID:           int64(log.ID),
		TaskId:       log.TaskId,
		Status:       log.Status,
		StatusCode:   log.StatusCode,
		ErrorMsg:     log.ErrorMsg,
		PlatformType: log.PlatformType,
		MsgType:      log.MsgType,
		WebhookUrl:   sanitizeWebhookURL(log.WebhookUrl),
		RequestBody:  log.RequestBody,
		ResponseBody: truncate(log.ResponseBody, 2000),
		Payload:      log.Payload,
		Duration:     log.Duration,
		RetryCount:   log.RetryCount,
		ChannelId:    log.ChannelId,
		ChannelName:  log.ChannelName,
		TemplateId:   log.TemplateId,
		CreatedAt:    log.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

func FromSendLogList(logs []*models.SendLog) []*SendLogResponse {
	result := make([]*SendLogResponse, 0, len(logs))
	for _, l := range logs {
		result = append(result, FromSendLog(l))
	}
	return result
}

// truncate 按字节预算截断（rune 对齐，不切断多字节字符），超预算追加省略号。
func truncate(s string, maxLen int) string {
	out, truncated := stringx.TruncBytes(s, maxLen)
	if truncated {
		return out + "..."
	}
	return out
}
