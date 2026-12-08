package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/oekit/logx"
	"github.com/oekit/pkg/cache"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

var holidayLog = logx.NewSlogLogger("octopus-holiday")

// holidayCacheTTL 假期状态缓存时长。回源成功按此刷新；回源失败由
// StaleIfError 兜底旧值（fail-open，pkg#11）。
const holidayCacheTTL = 30 * time.Minute

// holidayResp 假期 API 响应（NNS 内网服务）
type holidayResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Date     string `json:"date"`
		IsOffDay bool   `json:"isOffDay"`
		Name     string `json:"name"`
	} `json:"data"`
}

// HolidayChecker 假期状态检查器：判断今天是否休息日（任务 holidayTactics 消费）。
//
// 单值缓存收编 pkg/cache SingleValue（pkg#213，v0.41.0）——单值 TTL 缓存不再
// 借键值形态（常量键 + 哑参退役）；并发首查合并 + TTL 过期回源 + StaleIfError
// 兜底旧值 fail-open 语义由库承载。原手搓语义逐条对齐：
// 回源失败/非0码 → 返回上次结果（库的 StaleIfError）；首次无真值失败 → 零值
// false（Get 返 ErrNoValue/error，IsHoliday 兜底 false，不阻断发送）。
type HolidayChecker struct {
	cache       *cache.SingleValue[bool]
	serviceName string
	path        string
}

func NewHolidayChecker(serviceName, path string) *HolidayChecker {
	svc, path2 := serviceName, path
	return &HolidayChecker{
		cache: cache.NewSingleValue[bool](cache.SingleValueConfig[bool]{
			TTL: holidayCacheTTL,
			Source: func(ctx context.Context) (*bool, error) {
				resp := holidayResp{}
				err := nnsutil.CallHTTP(ctx, svc, "GET", path2, nil, &resp)
				if err != nil {
					holidayLog.CtxWarnf(ctx, "[HolidayChecker] 假期 API 请求失败: %v", err)
					return nil, err
				}
				if resp.Code != 0 {
					holidayLog.CtxWarnf(ctx, "[HolidayChecker] 假期 API 返回非0码 %d", resp.Code)
					return nil, fmt.Errorf("holiday api code=%d", resp.Code)
				}
				holidayLog.CtxInfof(ctx, "[HolidayChecker] 假期状态已刷新: date=%s, isOffDay=%v, name=%s",
					resp.Data.Date, resp.Data.IsOffDay, resp.Data.Name)
				return &resp.Data.IsOffDay, nil
			},
			StaleIfError: true,
		}),
		serviceName: svc,
		path:        path2,
	}
}

// IsHoliday 今天是否休息日。回源失败且无历史真值时返回 false（不阻断发送）。
func (h *HolidayChecker) IsHoliday(ctx context.Context) bool {
	if h.serviceName == "" {
		return false
	}
	v, err := h.cache.Get(ctx)
	if err != nil {
		holidayLog.CtxWarnf(ctx, "[HolidayChecker] 假期状态不可用（无缓存真值），按工作日处理: %v", err)
		return false
	}
	return *v
}

// ShouldSkip 按 holidayTactics 判定本次发送是否跳过（""/"不操作" 恒不跳过）
func (h *HolidayChecker) ShouldSkip(ctx context.Context, holidayTactics string) bool {
	if holidayTactics == "" || holidayTactics == "不操作" {
		return false
	}

	isHoliday := h.IsHoliday(ctx)

	switch holidayTactics {
	case "只在工作日":
		if isHoliday {
			holidayLog.CtxInfof(ctx, "[HolidayChecker] 今天是假日，策略[只在工作日]跳过发送")
			return true
		}
	case "只在假日":
		if !isHoliday {
			holidayLog.CtxInfof(ctx, "[HolidayChecker] 今天是工作日，策略[只在假日]跳过发送")
			return true
		}
	}
	return false
}
