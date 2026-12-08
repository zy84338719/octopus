package dto

import (
	"github.com/zy84338719/octopus/internal/models"
)

// FromBotType 平台类型 → 响应结构
func FromBotType(bt *models.BotType) *BotTypeResponse {
	if bt == nil {
		return nil
	}
	return &BotTypeResponse{
		ID:               bt.ID,
		Type:             bt.Type,
		Name:             bt.Name,
		Desc:             bt.Desc,
		DemoInfo:         bt.DemoInfo,
		Icon:             bt.Icon,
		PayloadTemplates: bt.PayloadTemplates,
		DefaultHeaders:   bt.DefaultHeaders,
		HttpMethod:       bt.HttpMethod,
		SignatureMethod:  bt.SignatureMethod,
		IsSystem:         bt.IsSystem,
		ConfigSchema:     bt.ConfigSchema,
	}
}

func FromBotTypeList(types []models.BotType) []*BotTypeResponse {
	result := make([]*BotTypeResponse, 0, len(types))
	for i := range types {
		result = append(result, FromBotType(&types[i]))
	}
	return result
}
