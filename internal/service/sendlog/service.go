package sendlog

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/oekit/pkg/timex"
	octopus_send_log "github.com/zy84338719/octopus/biz/model/octopus_send_log"
	"github.com/zy84338719/octopus/internal/dto"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/pkg"
)

type SendLogService struct {
	repo *repository.RepoContainer
}

func NewSendLogService() *SendLogService {
	return &SendLogService{repo: repository.Default}
}

func (s *SendLogService) List(ctx context.Context, req *octopus_send_log.SendLogListReq, uid, role string) ([]*dto.SendLogResponse, int64, error) {
	page := int(req.GetPage())
	pageSize := int(req.GetPageSize())
	page, pageSize = pkg.NormalizePage(page, pageSize, 10, 200)

	var startTime, endTime time.Time
	if req.IsSetStartTime() && req.GetStartTime() != "" {
		t, err := parseTimeParam(req.GetStartTime())
		if err != nil {
			return nil, 0, err
		}
		startTime = t
	}
	if req.IsSetEndTime() && req.GetEndTime() != "" {
		t, err := parseTimeParam(req.GetEndTime())
		if err != nil {
			return nil, 0, err
		}
		endTime = t
	}

	taskId := uint(req.GetTaskId())
	status := req.GetStatus()
	platformType := uint(0)
	if req.IsSetPlatformType() && req.GetPlatformType() != "" {
		v, _ := strconv.ParseUint(req.GetPlatformType(), 10, 32)
		platformType = uint(v)
	}

	logs, total, err := s.repo.SendLog.ListByScope(ctx, uid, role, taskId, status, platformType, startTime, endTime, page, pageSize)
	if err != nil {
		return nil, 0, err
	}

	return dto.FromSendLogList(logs), total, nil
}

func (s *SendLogService) Stats(ctx context.Context, req *octopus_send_log.SendLogStatsReq, uid, role string) ([]*octopus_send_log.SendLogStatsItem, int64, error) {
	var startTime, endTime time.Time
	if req.IsSetStartTime() && req.GetStartTime() != "" {
		t, err := parseTimeParam(req.GetStartTime())
		if err != nil {
			return nil, 0, err
		}
		startTime = t
	}
	if req.IsSetEndTime() && req.GetEndTime() != "" {
		t, err := parseTimeParam(req.GetEndTime())
		if err != nil {
			return nil, 0, err
		}
		endTime = t
	}

	stats, err := s.repo.SendLog.StatsByScope(ctx, uid, role, startTime, endTime)
	if err != nil {
		return nil, 0, err
	}

	var total int64
	items := make([]*octopus_send_log.SendLogStatsItem, 0, len(stats))
	for _, st := range stats {
		total += st.Count
		items = append(items, &octopus_send_log.SendLogStatsItem{
			Status: &st.Status,
			Count:  &st.Count,
		})
	}
	return items, total, nil
}

// parseTimeParam 解析列表/统计接口的时间过滤参数（两种输入格式）：
// 布局回退循环单源委托 oekit/pkg/timex.ParseFirst（无时区 layout 按 UTC，
// 与旧 time.Parse 口径一致）。
func parseTimeParam(s string) (time.Time, error) {
	if t, ok := timex.ParseFirst(s, "2006-01-02 15:04:05", "2006-01-02"); ok {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid time format: %q (want YYYY-MM-DD[ HH:MM:SS])", s)
}
