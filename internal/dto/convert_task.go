package dto

import (
	"math"

	"github.com/zy84338719/octopus/internal/models"
)

func FromTaskTimer(t *models.TaskTimer, triggerTime int64) *TaskTimerResponse {
	if t == nil {
		return nil
	}
	return &TaskTimerResponse{
		ID:                int64(t.ID),
		Name:              t.Name,
		JobKey:            t.JobKey,
		SpecialData:       t.SpecialData,
		Status:            t.Status,
		HolidayTactics:    t.HolidayTactics,
		TemplateId:        int64(t.TemplateId),
		ChannelId:         int64(t.ChannelId),
		Variables:         t.Variables,
		TriggerTime:       triggerTime,
		TriggerToken:      t.TriggerToken,
		Username:          t.Uid,
		DigestWindowHours: t.DigestWindowHours,
		CreatedAt:         t.CreatedAt.UnixMilli(),
		UpdatedAt:         t.UpdatedAt.UnixMilli(),
	}
}

func FromTaskTimerList(tasks []*models.TaskTimer, triggerTimeMap map[string]string) []*TaskTimerResponse {
	result := make([]*TaskTimerResponse, 0, len(tasks))
	for _, t := range tasks {
		var triggerTime int64
		if triggerTimeMap != nil {
			if ts, ok := triggerTimeMap[t.JobKey]; ok && ts != "" {
				// 容错契约保留（历史值可能混入非数字字符）：逐字符提取数字拼接。
				// 补齐溢出护栏——此前超长串会静默回绕成负数，按坏值回 0 处理。
				for _, ch := range ts {
					if ch < '0' || ch > '9' {
						continue
					}
					d := int64(ch - '0')
					if triggerTime > (math.MaxInt64-d)/10 {
						triggerTime = 0
						break
					}
					triggerTime = triggerTime*10 + d
				}
			}
		}
		result = append(result, FromTaskTimer(t, triggerTime))
	}
	return result
}
