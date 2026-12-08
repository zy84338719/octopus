package msgtemplate

import (
	"context"
	"fmt"

	octopus_msg_template "github.com/zy84338719/octopus/biz/model/octopus_msg_template"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	servicecommon "github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/pkg"
)

var ErrMsgTemplateNameDuplicate = pkg.NewBadRequest("消息模板名称已存在")

type MsgTemplateService struct {
	repo *repository.RepoContainer
}

func NewMsgTemplateService() *MsgTemplateService {
	return &MsgTemplateService{repo: repository.Default}
}

func (s *MsgTemplateService) Create(ctx context.Context, req *octopus_msg_template.MsgTemplateCreateReq, uid string) (*models.MsgTemplate, error) {
	if req.Name == "" {
		return nil, pkg.NewBadRequest("模板名称不能为空")
	}
	if req.TemplateContent == "" {
		return nil, pkg.NewBadRequest("模板内容不能为空")
	}
	if err := engine.ValidateVariablesDef(req.GetVariables()); err != nil {
		return nil, err
	}

	category := req.GetCategory()
	if category == "" {
		category = "custom"
	}

	t := &models.MsgTemplate{
		Name:            req.Name,
		TemplateContent: req.TemplateContent,
		Variables:       req.GetVariables(),
		Category:        category,
		Description:     req.GetDescription(),
		IsDefault:       false,
		Uid:             uid,
	}

	if err := s.repo.MsgTemplate.Create(ctx, t); err != nil {
		return nil, err
	}

	return t, nil
}

func (s *MsgTemplateService) Update(ctx context.Context, req *octopus_msg_template.MsgTemplateUpdateReq, uid, role string) (*models.MsgTemplate, error) {
	t, err := s.repo.MsgTemplate.FindByIdAndScope(ctx, uint(req.ID), uid, role)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, servicecommon.ErrNotFound
	}

	if req.IsSetName() {
		t.Name = req.GetName()
	}
	if req.IsSetTemplateContent() {
		t.TemplateContent = req.GetTemplateContent()
	}
	if req.IsSetVariables() {
		if err := engine.ValidateVariablesDef(req.GetVariables()); err != nil {
			return nil, err
		}
		t.Variables = req.GetVariables()
	}
	if req.IsSetCategory() {
		t.Category = req.GetCategory()
	}
	if req.IsSetDescription() {
		t.Description = req.GetDescription()
	}

	if err := s.repo.MsgTemplate.Update(ctx, t); err != nil {
		return nil, err
	}

	return t, nil
}

func (s *MsgTemplateService) Delete(ctx context.Context, id uint, uid, role string) error {
	t, err := s.repo.MsgTemplate.FindByIdAndScope(ctx, id, uid, role)
	if err != nil {
		return err
	}
	if t == nil {
		return servicecommon.ErrNotFound
	}
	// 引用保护：被定时任务引用的模板不允许删除
	if n, err := s.repo.TaskTimer.CountByTemplateId(ctx, id); err != nil {
		return err
	} else if n > 0 {
		return pkg.NewBadRequest(fmt.Sprintf("模板仍被 %d 个定时任务引用，请先解除引用", n))
	}

	return s.repo.MsgTemplate.Delete(ctx, id)
}

func (s *MsgTemplateService) List(ctx context.Context, category string, uid, role string) ([]*models.MsgTemplate, error) {
	return s.repo.MsgTemplate.ListByScope(ctx, uid, role, category)
}
