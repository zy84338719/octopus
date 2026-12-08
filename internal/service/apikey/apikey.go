package apikey

import (
	"context"
	"crypto/subtle"
	"fmt"
	"time"

	"github.com/oekit/authx/uidgen"
	"github.com/oekit/concurrency/async"
	"github.com/oekit/pkg/encoding"
	"github.com/oekit/pkg/ptrx"

	"github.com/oekit/concurrency/ratelimit"
	apikeymodel "github.com/zy84338719/octopus/biz/model/octopus_apikey"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/pkg"
)

// errInvalid 用户输入校验错误（BizError 400——middleware.Fail 按业务码映射，不落 500）
func errInvalid(msg string) error { return pkg.NewBadRequest(msg) }

// errNotFound 资源不存在（BizError 404）
func errNotFound(msg string) error { return pkg.NewNotFound(msg) }

// KeyTag 明文密钥前缀（识别用，泄漏扫描/日志脱敏均可按它匹配）
const KeyTag = "ok_"

// prefixLen 前缀列长度（含 "ok_" tag）：定位候选行用，熵约 36bit，配合哈希比对足够
const prefixLen = 12

// DefaultRateLimitPerMin key 未配置配额时的默认调用限速
const DefaultRateLimitPerMin = 60

// ApiKeyService 集成方 API Key 管理（P3⑥）：库内只存 sha256，明文仅 Create 返回一次
type ApiKeyService struct {
	repo *repository.RepoContainer
}

func NewApiKeyService() *ApiKeyService {
	return &ApiKeyService{repo: repository.Default}
}

// List 列表（非 admin 只见自己的 key）
func (s *ApiKeyService) List(ctx context.Context, uid, role string) ([]*apikeymodel.ApiKeyItem, int64, error) {
	items, err := s.repo.ApiKey.ListByScope(ctx, uid, role)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*apikeymodel.ApiKeyItem, 0, len(items))
	for _, it := range items {
		out = append(out, toItem(it))
	}
	return out, int64(len(items)), nil
}

// Create 生成并保存新 key，明文仅本次返回（service 层不落日志、不缓存）
func (s *ApiKeyService) Create(ctx context.Context, req *apikeymodel.ApiKeyCreateReq, uid, role string) (string, *apikeymodel.ApiKeyItem, error) {
	name := req.GetName()
	if name == "" || len(name) > 64 {
		return "", nil, errInvalid("name is required (1-64 chars)")
	}
	rateLimit := int(req.GetRateLimitPerMin())
	if rateLimit < 0 || rateLimit > 10000 {
		return "", nil, errInvalid("rateLimitPerMin must be in [0, 10000] (0 = default)")
	}

	full, prefix, hash, err := generateKey()
	if err != nil {
		return "", nil, fmt.Errorf("generate key failed: %w", err)
	}
	row := &models.ApiKey{
		Name:            name,
		KeyHash:         hash,
		KeyPrefix:       prefix,
		Uid:             uid,
		RateLimitPerMin: rateLimit,
		Enabled:         true,
	}
	if err := s.repo.ApiKey.Create(ctx, row); err != nil {
		return "", nil, err
	}
	return full, toItem(row), nil
}

// Update 更新名称/配额/启停（非 admin 只能改自己的；key 本身不可改，只能删了重建）
func (s *ApiKeyService) Update(ctx context.Context, req *apikeymodel.ApiKeyUpdateReq, uid, role string) error {
	row, err := s.repo.ApiKey.FindByIdAndScope(ctx, uint(req.GetID()), uid, role)
	if err != nil {
		return err
	}
	if row == nil {
		return errNotFound("api key not found")
	}
	if req.IsSetName() {
		if req.GetName() == "" || len(req.GetName()) > 64 {
			return errInvalid("name must be 1-64 chars")
		}
		row.Name = req.GetName()
	}
	if req.IsSetRateLimitPerMin() {
		v := int(req.GetRateLimitPerMin())
		if v < 0 || v > 10000 {
			return errInvalid("rateLimitPerMin must be in [0, 10000] (0 = default)")
		}
		row.RateLimitPerMin = v
	}
	if req.IsSetEnabled() {
		row.Enabled = req.GetEnabled()
	}
	return s.repo.ApiKey.Update(ctx, row)
}

// Delete 删除（非 admin 只能删自己的）
func (s *ApiKeyService) Delete(ctx context.Context, id uint, uid, role string) error {
	row, err := s.repo.ApiKey.FindByIdAndScope(ctx, id, uid, role)
	if err != nil {
		return err
	}
	if row == nil {
		return errNotFound("api key not found")
	}
	return s.repo.ApiKey.Delete(ctx, id)
}

// VerifyKey 认证链：前缀定位候选 → 常数时间哈希比对 → 启用校验。
// 无效与停用返回同一错误语义，不给枚举探针提供可区分信号。
func (s *ApiKeyService) VerifyKey(ctx context.Context, raw string) (*models.ApiKey, error) {
	if len(raw) <= prefixLen {
		return nil, errInvalid("invalid api key")
	}
	candidates, err := s.repo.ApiKey.FindByPrefix(ctx, raw[:prefixLen])
	if err != nil {
		return nil, err
	}
	want := []byte(encoding.Sha256(raw))
	for _, c := range candidates {
		if subtle.ConstantTimeCompare([]byte(c.KeyHash), want) == 1 {
			if !c.Enabled {
				return nil, errInvalid("invalid api key")
			}
			return c, nil
		}
	}
	return nil, errInvalid("invalid api key")
}

// TouchLastUsed 异步回写 last_used_at（60s 写合并节流：写失败撤销戳、下个请求立刻重试）。
// ctx 用于派生 DetachedContext：保留请求链路的 trace/value，但不继承请求取消
// （请求返回即取消，回写是后台收尾，不该被它打断）。
func (s *ApiKeyService) TouchLastUsed(ctx context.Context, id uint) {
	detached := async.DetachedContext(ctx)
	async.GoSafe(func() {
		ctx, cancel := context.WithTimeout(detached, 3*time.Second)
		defer cancel()
		_, _ = touchThrottle.Do(ctx, id, func(ctx context.Context) error {
			row, err := s.repo.ApiKey.FindById(ctx, id)
			if err != nil {
				return err // 库侧撤销本次戳：下个请求立刻重试
			}
			if row == nil {
				return nil
			}
			now := time.Now()
			row.LastUsedAt = &now
			return s.repo.ApiKey.Update(ctx, row)
		})
	})
}

// generateKey 生成 "ok_" + 40 hex 的明文密钥，返回（明文, 前缀, sha256 哈希）
func generateKey() (full, prefix, hash string, err error) {
	full = KeyTag + uidgen.RandomHex(20)
	prefix = full[:prefixLen]
	hash = encoding.Sha256(full)
	return
}

// touchThrottle last_used_at 回写节流（60s 写合并：窗口内首调执行、后续抑制；
// 写失败经 Do 撤销戳，下个请求立刻重试——concurrency#145 Throttle 收编，
// 本地 keyedthrottle 包退役）
var touchThrottle = ratelimit.NewThrottle[uint](time.Minute)

// ResetTouchThrottle 重置节流窗（测试用）
func ResetTouchThrottle() { touchThrottle = ratelimit.NewThrottle[uint](time.Minute) }

func toItem(k *models.ApiKey) *apikeymodel.ApiKeyItem {
	item := &apikeymodel.ApiKeyItem{
		ID:              ptrx.Of(int64(k.ID)),
		Name:            ptrx.Of(k.Name),
		KeyPrefix:       ptrx.Of(k.KeyPrefix),
		RateLimitPerMin: ptrx.Of(int32(k.RateLimitPerMin)),
		Enabled:         ptrx.Of(k.Enabled),
		CreatedAt:       ptrx.Of(k.CreatedAt.Format("2006-01-02 15:04:05")),
	}
	if k.LastUsedAt != nil {
		item.LastUsedAt = ptrx.Of(k.LastUsedAt.Format("2006-01-02 15:04:05"))
	}
	return item
}
