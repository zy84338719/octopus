package webhook

import (
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/repository"
)

var log = logx.NewSlogLogger("octopus")

type WebhookService struct {
	repo     *repository.RepoContainer
	renderer *engine.TemplateRenderer
}

func NewWebhookService() *WebhookService {
	return &WebhookService{
		repo:     repository.Default,
		renderer: engine.NewTemplateRenderer(),
	}
}

// SendRequest webhook 发送请求
type SendRequest struct {
	RawBody    []byte // 原始 JSON body
	ChannelId  uint
	Token      string
	TemplateId uint
	Uid        string
	TeamId     string
}
