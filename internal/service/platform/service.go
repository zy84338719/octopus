package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/oekit/gormx"
	octopus_platform "github.com/zy84338719/octopus/biz/model/octopus_platform"
	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/audit"
	"github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/pkg/validator"
)

type PlatformService struct {
	repo     *repository.RepoContainer
	audit    *audit.AuditService
	createMu sync.Mutex
}

func NewPlatformService() *PlatformService {
	return &PlatformService{repo: repository.Default, audit: audit.NewAuditService()}
}

// platformCreateAttempts type 分配的唯一冲突重试次数。createMu 只覆盖单进程，
// 多副本并发创建时仍可能撞 `type` 唯一索引——重算 MaxType 重试即可。
const platformCreateAttempts = 3

func (s *PlatformService) Create(ctx context.Context, req *octopus_platform.PlatformCreateReq, uid string) (*models.BotType, error) {
	if err := validator.ValidateJSON(req.PayloadTemplates); err != nil {
		return nil, fmt.Errorf("PayloadTemplates: %w", err)
	}

	s.createMu.Lock()
	defer s.createMu.Unlock()

	httpMethod := req.GetHTTPMethod()
	if httpMethod == "" {
		httpMethod = "POST"
	}

	botType := &models.BotType{
		Name:             req.Name,
		Desc:             req.GetDesc(),
		Icon:             req.GetIcon(),
		PayloadTemplates: req.PayloadTemplates,
		DefaultHeaders:   req.GetDefaultHeaders(),
		HttpMethod:       httpMethod,
		SignatureMethod:  req.GetSignatureMethod(),
		ConfigSchema:     req.GetConfigSchema(),
		DemoInfo:         req.GetDemoInfo(),
		IsSystem:         false,
		Uid:              uid,
	}

	var createErr error
	for attempt := 0; attempt < platformCreateAttempts; attempt++ {
		maxType, err := s.repo.BotType.MaxType(ctx)
		if err != nil {
			return nil, err
		}
		candidate := *botType
		candidate.Type = maxType + 1
		createErr = s.repo.BotType.Create(ctx, &candidate)
		if createErr == nil {
			botType = &candidate
			break
		}
		// 多副本并发：另一副本抢到了同一 type，重算后重试；其余错误原样上抛
		if !gormx.IsUniqueViolation(createErr) {
			return nil, createErr
		}
	}
	if createErr != nil {
		return nil, createErr
	}

	if defaultManager := adapter.GetDefaultManager(); defaultManager != nil {
		if reloadErr := defaultManager.Reload(botType); reloadErr != nil {
			return nil, fmt.Errorf("adapter reload failed: %w", reloadErr)
		}
	}

	auditSvc := s.audit
	auditDetail, _ := json.Marshal(map[string]string{"name": req.Name})
	auditSvc.Log(ctx, uid, "create", "platform", fmt.Sprintf("%d", botType.Type), string(auditDetail), "")

	return botType, nil
}

func (s *PlatformService) Update(ctx context.Context, req *octopus_platform.PlatformUpdateReq, uid, role string) (*models.BotType, error) {
	if req.GetPayloadTemplates() != "" {
		if err := validator.ValidateJSON(req.GetPayloadTemplates()); err != nil {
			return nil, fmt.Errorf("PayloadTemplates: %w", err)
		}
	}

	bt, err := s.repo.BotType.FindByType(ctx, uint(req.Type))
	if err != nil {
		return nil, err
	}
	if bt == nil {
		return nil, common.ErrNotFound
	}

	if !bt.IsSystem {
		if err := common.CheckScope(bt.Uid, uid, role); err != nil {
			return nil, err
		}
	}

	if bt.IsSystem {
		if req.GetDesc() != "" {
			bt.Desc = req.GetDesc()
		}
		if req.GetIcon() != "" {
			bt.Icon = req.GetIcon()
		}
	} else {
		if req.GetName() != "" {
			bt.Name = req.GetName()
		}
		if req.GetDesc() != "" {
			bt.Desc = req.GetDesc()
		}
		if req.GetIcon() != "" {
			bt.Icon = req.GetIcon()
		}
		if req.GetPayloadTemplates() != "" {
			bt.PayloadTemplates = req.GetPayloadTemplates()
		}
		if req.GetDefaultHeaders() != "" {
			bt.DefaultHeaders = req.GetDefaultHeaders()
		}
		if req.GetHTTPMethod() != "" {
			bt.HttpMethod = req.GetHTTPMethod()
		}
		if req.GetSignatureMethod() != "" {
			bt.SignatureMethod = req.GetSignatureMethod()
		}
		if req.GetConfigSchema() != "" {
			bt.ConfigSchema = req.GetConfigSchema()
		}
		if req.GetDemoInfo() != "" {
			bt.DemoInfo = req.GetDemoInfo()
		}
	}

	if err := s.repo.BotType.Update(ctx, bt); err != nil {
		return nil, err
	}

	if defaultManager := adapter.GetDefaultManager(); defaultManager != nil {
		if reloadErr := defaultManager.Reload(bt); reloadErr != nil {
			return nil, fmt.Errorf("adapter reload failed: %w", reloadErr)
		}
	}

	auditSvc := s.audit
	auditDetail, _ := json.Marshal(map[string]string{"name": bt.Name})
	auditSvc.Log(ctx, uid, "update", "platform", fmt.Sprintf("%d", bt.Type), string(auditDetail), "")

	return bt, nil
}

func (s *PlatformService) Delete(ctx context.Context, typeId uint, uid, role string) error {
	bt, err := s.repo.BotType.FindByType(ctx, typeId)
	if err != nil {
		return err
	}
	if bt == nil {
		return common.ErrNotFound
	}
	if bt.IsSystem {
		return common.ErrSystemPlatformCannotDelete
	}

	if err := common.CheckScope(bt.Uid, uid, role); err != nil {
		return err
	}

	if err := s.repo.BotType.Delete(ctx, typeId); err != nil {
		return err
	}

	if defaultManager := adapter.GetDefaultManager(); defaultManager != nil {
		defaultManager.Unregister(typeId)
	}

	auditSvc := audit.NewAuditService()
	auditSvc.Log(ctx, uid, "delete", "platform", fmt.Sprintf("%d", typeId), "", "")
	return nil
}

func (s *PlatformService) List(ctx context.Context, systemOnly bool, uid, role string) ([]models.BotType, error) {
	if systemOnly {
		return s.repo.BotType.ListBySystemOnly(ctx)
	}
	return s.repo.BotType.ListByScope(ctx, uid, role)
}

func (s *PlatformService) Detail(ctx context.Context, typeId uint) (*models.BotType, error) {
	bt, err := s.repo.BotType.FindByType(ctx, typeId)
	if err != nil {
		return nil, err
	}
	if bt == nil {
		return nil, common.ErrNotFound
	}
	return bt, nil
}

func (s *PlatformService) Preview(ctx context.Context, platformType uint, payloadTemplate, content, msgType string, extraJSON string) (string, error) {
	mt := adapter.MsgType(msgType)

	var extraMap map[string]interface{}
	if extraJSON != "" {
		if err := json.Unmarshal([]byte(extraJSON), &extraMap); err != nil {
			return "", err
		}
	}

	if payloadTemplate != "" {
		tmpBotType := &models.BotType{
			Name:             "preview",
			PayloadTemplates: payloadTemplate,
			HttpMethod:       "POST",
		}
		ta, err := adapter.NewTemplateAdapter(tmpBotType)
		if err != nil {
			return "", err
		}
		payload, err := ta.BuildPayload(content, mt, extraMap)
		if err != nil {
			return "", err
		}
		return string(payload), nil
	}

	if platformType != 0 {
		defaultManager := adapter.GetDefaultManager()
		if defaultManager == nil {
			return "", common.ErrAdapterManagerNotInit
		}
		ta := defaultManager.Get(platformType)
		if ta == nil {
			return "", common.ErrNotFound
		}
		payload, err := ta.BuildPayload(content, mt, extraMap)
		if err != nil {
			return "", err
		}
		return string(payload), nil
	}

	return "", common.ErrMissingParams
}
