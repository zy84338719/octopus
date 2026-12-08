package inbox

import (
	"context"
	"github.com/oekit/pkg/ptrx"

	inboxmodel "github.com/zy84338719/octopus/biz/model/octopus_inbox"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/pkg"
)

// InboxService 站内收件箱查询/已读（写入在入站接入链路完成）
type InboxService struct {
	repo *repository.RepoContainer
}

func NewInboxService() *InboxService { return &InboxService{repo: repository.Default} }

// List 分页查询当前用户的收件箱（附未读数，便于前端角标）
func (s *InboxService) List(ctx context.Context, req *inboxmodel.InboxListReq, uid, role string) ([]*inboxmodel.InboxItem, int64, int64, error) {
	filter := repository.InboxFilter{
		Uid:        uid,
		Role:       role,
		UnreadOnly: req.GetUnreadOnly(),
		Source:     req.GetSource(),
		Priority:   req.GetPriority(),
		Page:       int(req.GetPage()),
		PageSize:   int(req.GetPageSize()),
	}
	filter.Page, filter.PageSize = pkg.NormalizePage(filter.Page, filter.PageSize, 20, 200)
	items, total, err := s.repo.Inbox.List(ctx, filter)
	if err != nil {
		return nil, 0, 0, err
	}
	unread, err := s.repo.Inbox.UnreadCount(ctx, uid, role)
	if err != nil {
		return nil, 0, 0, err
	}

	out := make([]*inboxmodel.InboxItem, 0, len(items))
	for _, it := range items {
		out = append(out, toItem(it))
	}
	return out, total, unread, nil
}

// UnreadCount 当前用户未读数
func (s *InboxService) UnreadCount(ctx context.Context, uid, role string) (int64, error) {
	return s.repo.Inbox.UnreadCount(ctx, uid, role)
}

// MarkRead 标记已读（指定 ids 或全部），返回实际标记条数
func (s *InboxService) MarkRead(ctx context.Context, req *inboxmodel.InboxReadReq, uid, role string) (int64, error) {
	ids := make([]uint, 0, len(req.GetIds()))
	for _, id := range req.GetIds() {
		if id > 0 {
			ids = append(ids, uint(id))
		}
	}
	return s.repo.Inbox.MarkRead(ctx, uid, role, ids, req.GetAll())
}

func toItem(it *models.InboxItem) *inboxmodel.InboxItem {
	read := it.ReadAt != nil
	return &inboxmodel.InboxItem{
		ID:          ptrx.Of(int64(it.ID)),
		Source:      ptrx.Of(it.Source),
		Ref:         ptrx.Of(it.Ref),
		Title:       ptrx.Of(it.Title),
		Content:     ptrx.Of(it.Content),
		Priority:    ptrx.Of(it.Priority),
		ChannelName: ptrx.Of(it.IngestChannelName),
		Read_:       ptrx.Of(read),
		CreatedAt:   ptrx.Of(it.CreatedAt.UnixMilli()),
	}
}
