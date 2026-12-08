package task

// 任务执行器：调度已委托 zeus task 平台（HTTP 执行器到点回调
// POST /api/v2/task/trigger/{token}），本文件只负责"执行一次任务"：
// 假期策略 → 特殊数据（内容源）→ 新模式走 ChannelDispatcher / 旧模式走 Sender。

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/oekit/logx"
	"github.com/oekit/pkg/stringx"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/content"
)

var execLog = logx.NewSlogLogger("octopus")

// SpecialData 特殊数据定义（内容源注入变量）
type SpecialData struct {
	Type  string      `json:"type"`
	Data  interface{} `json:"data"`
	Cycle string      `json:"cycle"`
}

// resolveSpecialData 解析任务的特殊数据变量：
// simple key-value 格式（{"content":"xxx"}）直接用；内容源 Data 格式则执行内容源取值。
func resolveSpecialData(ctx context.Context, task *models.TaskTimer) map[string]string {
	if task.SpecialData == "" {
		return map[string]string{}
	}
	var simple map[string]string
	if err := json.Unmarshal([]byte(task.SpecialData), &simple); err == nil && len(simple) > 0 {
		return simple
	}
	// 内容源 Data 格式（含 type 字段）
	var sources map[string]SpecialData
	d := make(map[string]string)
	if err := json.Unmarshal([]byte(task.SpecialData), &sources); err != nil {
		execLog.CtxWarnf(ctx, "[TaskExec] 解析特殊数据失败: taskId=%d, err=%v", task.ID, err)
		return d
	}
	for key, data := range sources {
		cfg := map[string]interface{}{
			"data":  data.Data,
			"cycle": data.Cycle,
			"key":   task.JobKey + key,
		}
		result, err := content.ExecuteSource(ctx, data.Type, cfg)
		if err != nil {
			execLog.CtxWarnf(ctx, "[TaskExec] 内容源 %s 执行失败: taskId=%d, err=%v", data.Type, task.ID, err)
			continue
		}
		d[key] = result
	}
	return d
}

// Execute 执行一次任务（触发端点与测试发送共用）：
// 假期策略跳过 → 特殊数据解析 → 新模式（template+channel）走 ChannelDispatcher，旧模式走 Sender。
// 返回是否真正执行（假期策略命中时返回 false, nil）。
func Execute(ctx context.Context, task *models.TaskTimer) (bool, error) {
	holiday := engine.NewHolidayChecker("moyu-server", "/api/v2/life/holiday/date")
	if holiday.ShouldSkip(ctx, task.HolidayTactics) {
		execLog.CtxInfof(ctx, "[TaskExec] 跳过任务 %s（假期策略: %s）", task.Name, task.HolidayTactics)
		return false, nil
	}

	specialData := resolveSpecialData(ctx, task)

	// digest 模式（P3.2）：聚合窗口内未消化的站内通知为一条摘要
	if task.DigestWindowHours > 0 && task.TemplateId > 0 && task.ChannelId > 0 {
		return executeDigest(ctx, task, specialData)
	}

	// 新模式：模板 + 通道 → ChannelDispatcher
	if task.TemplateId > 0 && task.ChannelId > 0 {
		execLog.CtxInfof(ctx, "[TaskExec] 通过通道发送: taskId=%d, templateId=%d, channelId=%d",
			task.ID, task.TemplateId, task.ChannelId)
		variables := map[string]string{}
		if task.Variables != "" {
			if err := json.Unmarshal([]byte(task.Variables), &variables); err != nil {
				execLog.CtxWarnf(ctx, "[TaskExec] 解析变量失败: taskId=%d, err=%v", task.ID, err)
			}
		}
		for k, v := range specialData {
			variables[k] = v
		}
		dispatcher := engine.DefaultDispatcher
		if dispatcher == nil {
			return true, fmt.Errorf("send dispatcher not initialized (database disabled?)")
		}
		resp, err := dispatcher.Dispatch(ctx, &engine.SendRequest{
			TemplateId: task.TemplateId,
			ChannelIds: []uint{task.ChannelId},
			Variables:  variables,
			Uid:        task.Uid,
		})
		if err != nil {
			return true, err
		}
		for _, r := range resp.Results {
			if r.Status != "success" {
				execLog.CtxWarnf(ctx, "[TaskExec] 通道发送失败: taskId=%d, channel=%s, err=%s",
					task.ID, r.ChannelName, r.Error)
			}
		}
		recordSendTime(ctx, task.JobKey)
		return true, nil
	}

	// 旧模式（无 template+channel）已退役，线上应无此数据；保留 warn 便于排查
	execLog.CtxWarnf(ctx, "[TaskExec] 旧模式任务跳过（无 templateId+channelId）: taskId=%d, name=%s", task.ID, task.Name)
	return true, nil
}

func recordSendTime(ctx context.Context, jobKey string) {
	if infra.Redis == nil {
		return
	}
	if _, err := infra.Redis.Set(ctx, "Send:"+jobKey, time.Now().UnixMilli(), time.Hour*24*7).Result(); err != nil {
		execLog.CtxWarnf(ctx, "[TaskExec] 记录发送时间失败: key=%s, err=%v", jobKey, err)
	}
}

// digest 聚合上限：摘要最多列出的条目数（超出部分以"另有 N 条"收尾）
const digestMaxItems = 50

// executeDigest digest 模式：把任务归属人窗口内未消化的站内通知聚合成摘要，
// 用任务绑定模板渲染（变量 digestCount/digestWindow/digestItems + 任务静态变量）后发到绑定通道，
// 成功后标记已消化（防重复聚合）。无待消化条目时空跑（仍算执行成功，避免 zeus task 误告警）。
func executeDigest(ctx context.Context, task *models.TaskTimer, specialData map[string]string) (bool, error) {
	since := time.Now().Add(-time.Duration(task.DigestWindowHours) * time.Hour)
	items, err := repository.Default.Inbox.ListDueForDigest(ctx, task.Uid, since, digestMaxItems+1)
	if err != nil {
		return true, fmt.Errorf("query inbox items failed: %w", err)
	}
	if len(items) == 0 {
		execLog.CtxInfof(ctx, "[TaskExec] digest 空跑（无待消化通知）: taskId=%d", task.ID)
		recordSendTime(ctx, task.JobKey)
		return true, nil
	}
	overflow := 0
	if len(items) > digestMaxItems {
		overflow = len(items) - digestMaxItems
		items = items[:digestMaxItems]
	}

	vars := map[string]string{
		"digestCount":  strconv.Itoa(len(items) + overflow),
		"digestWindow": strconv.Itoa(task.DigestWindowHours),
		"digestItems":  formatDigestItems(items, overflow),
	}
	if task.Variables != "" {
		var static map[string]string
		if err := json.Unmarshal([]byte(task.Variables), &static); err == nil {
			for k, v := range static {
				vars[k] = v
			}
		}
	}
	for k, v := range specialData {
		vars[k] = v
	}

	execLog.CtxInfof(ctx, "[TaskExec] digest 发送: taskId=%d, count=%d, window=%dh",
		task.ID, len(items)+overflow, task.DigestWindowHours)
	dispatcher := engine.DefaultDispatcher
	if dispatcher == nil {
		return true, fmt.Errorf("send dispatcher not initialized (database disabled?)")
	}
	resp, err := dispatcher.Dispatch(ctx, &engine.SendRequest{
		TemplateId: task.TemplateId,
		ChannelIds: []uint{task.ChannelId},
		Variables:  vars,
		Uid:        task.Uid,
	})
	if err != nil {
		return true, err
	}
	for _, r := range resp.Results {
		if r.Status != models.SendStatusSuccess {
			return true, fmt.Errorf("digest channel[%d] %s failed: %s", r.ChannelId, r.ChannelName, r.Error)
		}
	}

	// 发送成功才标记消化（失败保留待下轮重聚合）
	ids := make([]uint, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if err := repository.Default.Inbox.MarkDigested(ctx, ids, time.Now()); err != nil {
		execLog.CtxWarnf(ctx, "[TaskExec] digest 标记消化失败: taskId=%d, err=%v", task.ID, err)
	}
	recordSendTime(ctx, task.JobKey)
	return true, nil
}

// formatDigestItems 摘要条目列表："HH:MM [来源] 标题" 逐行列出，超长截断
func formatDigestItems(items []*models.InboxItem, overflow int) string {
	var sb strings.Builder
	for i, it := range items {
		if i > 0 {
			sb.WriteByte('\n')
		}
		title := stringx.FirstN(it.Title, 60, "…")
		sb.WriteString(fmt.Sprintf("%d. %s [%s] %s",
			i+1, it.CreatedAt.Format("15:04"), it.Source, title))
	}
	if overflow > 0 {
		sb.WriteString(fmt.Sprintf("\n……另有 %d 条", overflow))
	}
	return sb.String()
}
