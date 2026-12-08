// Package alertticket 告警工单运维（P1 收尾）：firing/resolved 可视化 + 手动关单。
// 工单的创建/恢复在入向告警接入链路（webhook service），本包只做查询与人工终结。
package alertticket

import (
	"context"
	"time"

	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	servicecommon "github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/pkg"
)

var log = logx.NewSlogLogger("octopus-alert-ticket")

// Service 工单查询与手动关单
type Service struct {
	repo *repository.RepoContainer
}

func NewService() *Service {
	return &Service{repo: repository.Default}
}

// List 工单列表（status/source 过滤 + 分页，按创建时间倒序；非 admin 仅本人）
func (s *Service) List(ctx context.Context, status, source string, page, pageSize int, uid, role string) ([]*models.AlertTicket, int64, error) {
	page, pageSize = pkg.NormalizePage(page, pageSize, 20, 200)
	return s.repo.AlertTicket.ListByFilter(ctx, status, source, page, pageSize, uid, role)
}

// Resolve 手动关单：把 firing 工单置为 resolved（升级链随之停止）。
// 非 admin 只能关自己的工单；已 resolved 的工单重复关单返回 400；resolved_at 为当前时间。
func (s *Service) Resolve(ctx context.Context, id uint, reason, uid, role string) error {
	ticket, err := s.repo.AlertTicket.FindById(ctx, id)
	if err != nil {
		return err
	}
	if ticket == nil {
		return pkg.NewNotFound("alert ticket not found")
	}
	if err := servicecommon.CheckScope(ticket.Uid, uid, role); err != nil {
		return err
	}
	if ticket.Status == models.AlertTicketStatusResolved {
		return pkg.NewBadRequest("工单已恢复，无需重复关单")
	}
	now := time.Now()
	ticket.Status = models.AlertTicketStatusResolved
	ticket.ResolvedAt = &now
	if reason != "" {
		// 关单原因并入标题尾注，列表页可见
		ticket.Title += "（人工关单：" + reason + "）"
	}
	if err := s.repo.AlertTicket.Update(ctx, ticket); err != nil {
		return err
	}
	log.CtxInfof(ctx, "[AlertTicket] ticket %d (%s) manually resolved (%s)", id, ticket.Fingerprint, reason)
	return nil
}
