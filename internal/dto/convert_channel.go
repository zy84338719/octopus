package dto

import (
	"github.com/zy84338719/octopus/internal/models"
)

func FromChannel(ch *models.Channel) *ChannelResponse {
	if ch == nil {
		return nil
	}
	return &ChannelResponse{
		ID:          ch.ID,
		Name:        ch.Name,
		Type:        ch.Type,
		Description: ch.Description,
		Config:      ch.Config,
		RefId:       ch.RefId,
		Status:      ch.Status,
		IsDefault:   ch.IsDefault,
		CreatorId:   ch.Uid,
		CreatedAt:   ch.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:   ch.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func FromChannelList(channels []*models.Channel) []*ChannelResponse {
	result := make([]*ChannelResponse, 0, len(channels))
	for _, ch := range channels {
		result = append(result, FromChannel(ch))
	}
	return result
}
