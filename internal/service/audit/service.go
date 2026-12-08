package audit

import (
	"context"

	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
)

var log = logx.NewSlogLogger("octopus")

type AuditService struct {
	repo *repository.RepoContainer
}

func NewAuditService() *AuditService {
	return &AuditService{repo: repository.Default}
}

func (s *AuditService) Log(ctx context.Context, uid, action, resource, resourceId, detail, ip string) {
	auditLog := &models.AuditLog{
		Uid:        uid,
		Action:     action,
		Resource:   resource,
		ResourceId: resourceId,
		Detail:     detail,
		IP:         ip,
	}
	if err := s.repo.AuditLog.Create(ctx, auditLog); err != nil {
		log.CtxWarnf(ctx, "[AuditService] write audit log failed: action=%s resource=%s resourceId=%s err=%v",
			action, resource, resourceId, err)
	}
}
