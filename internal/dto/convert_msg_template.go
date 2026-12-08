package dto

import (
	"github.com/zy84338719/octopus/internal/models"
)

func FromMsgTemplate(t *models.MsgTemplate) *MsgTemplateResponse {
	if t == nil {
		return nil
	}
	return &MsgTemplateResponse{
		ID:              int64(t.ID),
		Name:            t.Name,
		TemplateContent: t.TemplateContent,
		Variables:       t.Variables,
		Category:        t.Category,
		Description:     t.Description,
		IsDefault:       t.IsDefault,
		CreatorId:       t.Uid,
		CreatedAt:       t.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:       t.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func FromMsgTemplateList(templates []*models.MsgTemplate) []*MsgTemplateResponse {
	result := make([]*MsgTemplateResponse, 0, len(templates))
	for _, t := range templates {
		result = append(result, FromMsgTemplate(t))
	}
	return result
}
