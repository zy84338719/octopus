package subscriber

import (
	"context"

	"github.com/oekit/gormx/datatypes"
	"github.com/oekit/pkg/ptrx"

	submodel "github.com/zy84338719/octopus/biz/model/octopus_subscriber"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	servicecommon "github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/pkg"
)

// errInvalid 用户输入校验错误（BizError 400）；未找到走 pkg.NewNotFound
func errInvalid(msg string) error { return pkg.NewBadRequest(msg) }

// SubscriberService 订阅偏好管理（P3①）：路由规则 actions.subscribers 消费这些偏好
type SubscriberService struct {
	repo *repository.RepoContainer
}

func NewSubscriberService() *SubscriberService {
	return &SubscriberService{repo: repository.Default}
}

// List 列表（非 admin 只见自己的偏好）
func (s *SubscriberService) List(ctx context.Context, uid, role string) ([]*submodel.SubscriberItem, int64, error) {
	items, err := s.repo.Subscriber.ListByScope(ctx, uid, role)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*submodel.SubscriberItem, 0, len(items))
	for _, it := range items {
		out = append(out, toItem(it))
	}
	return out, int64(len(items)), nil
}

// Create 创建订阅偏好（uid 唯一；非 admin 只能为自己创建——Update/Delete 的
// scope 校验在创建口同样必须存在，否则普通用户可替他人写入通知偏好）。
func (s *SubscriberService) Create(ctx context.Context, req *submodel.SubscriberCreateReq, uid, role string) error {
	if req.UID == "" {
		return errInvalid("uid is required")
	}
	if err := servicecommon.CheckScope(req.GetUID(), uid, role); err != nil {
		return err
	}
	dup, err := s.repo.Subscriber.CountByUid(ctx, req.GetUID(), 0)
	if err != nil {
		return err
	}
	if dup > 0 {
		return errInvalid("subscriber already exists: " + req.GetUID())
	}
	sub := &models.Subscriber{
		Uid:         req.GetUID(),
		TeamId:      uid,
		DisplayName: req.GetDisplayName(),
		Enabled:     !req.IsSetEnabled() || req.GetEnabled(),
	}
	applyOptional(sub, req.GetDisplayName(), req.GetChannels(), req.GetSources(), req.QuietStartMin, req.QuietEndMin)
	return s.repo.Subscriber.Create(ctx, sub)
}

// Update 更新（非 admin 只能改自己的）
func (s *SubscriberService) Update(ctx context.Context, req *submodel.SubscriberUpdateReq, uid, role string) error {
	existing, err := s.repo.Subscriber.FindById(ctx, uint(req.ID))
	if err != nil {
		return err
	}
	if existing == nil {
		return pkg.NewNotFound("subscriber not found")
	}
	if err := servicecommon.CheckScope(existing.Uid, uid, role); err != nil {
		return err
	}
	if req.IsSetDisplayName() {
		existing.DisplayName = req.GetDisplayName()
	}
	if req.IsSetChannels() {
		existing.Channels = datatypes.JSONSlice[uint](toUintIds(req.GetChannels()))
	}
	if req.IsSetSources() {
		existing.Sources = datatypes.JSONSlice[string](req.GetSources())
	}
	if req.IsSetQuietStartMin() {
		v := int(req.GetQuietStartMin())
		existing.QuietStartMin = &v
	}
	if req.IsSetQuietEndMin() {
		v := int(req.GetQuietEndMin())
		existing.QuietEndMin = &v
	}
	if req.IsSetEnabled() {
		existing.Enabled = req.GetEnabled()
	}
	return s.repo.Subscriber.Update(ctx, existing)
}

// Delete 删除（非 admin 只能删自己的）
func (s *SubscriberService) Delete(ctx context.Context, id uint, uid, role string) error {
	existing, err := s.repo.Subscriber.FindById(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return pkg.NewNotFound("subscriber not found")
	}
	if err := servicecommon.CheckScope(existing.Uid, uid, role); err != nil {
		return err
	}
	return s.repo.Subscriber.Delete(ctx, id)
}

func applyOptional(sub *models.Subscriber, displayName string, channels []int64, sources []string, quietStart, quietEnd *int32) {
	if displayName != "" {
		sub.DisplayName = displayName
	}
	if channels != nil {
		sub.Channels = datatypes.JSONSlice[uint](toUintIds(channels))
	}
	if sources != nil {
		sub.Sources = datatypes.JSONSlice[string](sources)
	}
	if quietStart != nil {
		v := int(*quietStart)
		sub.QuietStartMin = &v
	}
	if quietEnd != nil {
		v := int(*quietEnd)
		sub.QuietEndMin = &v
	}
}

func toUintIds(ids []int64) []uint {
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			out = append(out, uint(id))
		}
	}
	return out
}

func toItem(it *models.Subscriber) *submodel.SubscriberItem {
	item := &submodel.SubscriberItem{
		ID:          ptrx.Of(int64(it.ID)),
		UID:         ptrx.Of(it.Uid),
		DisplayName: ptrx.Of(it.DisplayName),
		Sources:     it.Sources,
		Enabled:     ptrx.Of(it.Enabled),
		Quiet:       ptrx.Of(it.FormatQuiet()),
	}
	for _, c := range it.Channels {
		item.Channels = append(item.Channels, int64(c))
	}
	if it.QuietStartMin != nil {
		item.QuietStartMin = ptrx.Of(int32(*it.QuietStartMin))
	}
	if it.QuietEndMin != nil {
		item.QuietEndMin = ptrx.Of(int32(*it.QuietEndMin))
	}
	return item
}
