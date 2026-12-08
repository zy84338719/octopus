package task

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/oekit/pkg/encoding"

	octopus_task "github.com/zy84338719/octopus/biz/model/octopus_task"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	servicecommon "github.com/zy84338719/octopus/internal/service/common"
	"github.com/zy84338719/octopus/pkg"
	"github.com/zy84338719/octopus/pkg/validator"
)

type TaskService struct {
	repo *repository.RepoContainer
}

// tokenIndex 为 TriggerByToken 提供 O(1) 查找（sha256(trigger_token) → task），
// 避免每次 zeus task 回调都全表扫描启用任务。Create/Update/Delete 时失效重建。
//
// 必须进程级共享而非 TaskService 字段：handler/RPC 每个请求都 NewTaskService()，
// 实例字段会让索引每次重建、缓存形同虚设。键用 token 的 sha256 而不是明文：
// 查找走 Go map 的哈希路径（O(1)），不需要逐项 ConstantTimeCompare 全表扫描；
// 哈希不可逆，索引内存里也不常驻明文凭证。
var (
	tokenMu    sync.RWMutex
	tokenIndex map[string]*models.TaskTimer
)

func NewTaskService() *TaskService {
	return &TaskService{repo: repository.Default}
}

// validateTaskStatus 任务状态只接受 启用/停用（历史字段为中文枚举，存其它值任务永远无法被触发）
func validateTaskStatus(status string) error {
	if status != "启用" && status != "停用" {
		return pkg.NewBadRequest("status 只能是 启用 或 停用")
	}
	return nil
}

// validateRefs 校验任务引用：模板（本人或内置）与目标通道（本人 scope）必须存在，
// 接入类通道不能作为投递目标。跨租户 templateId/channelId 一律按无权处理。
func (s *TaskService) validateRefs(ctx context.Context, templateId, channelId uint, uid, role string) error {
	if templateId == 0 || channelId == 0 {
		return pkg.NewBadRequest("templateId 与 channelId 必填")
	}
	tmpl, err := s.repo.MsgTemplate.FindByIdAndScopeOrBuiltin(ctx, templateId, uid, role)
	if err != nil {
		return err
	}
	if tmpl == nil {
		return pkg.NewBadRequest(fmt.Sprintf("消息模板 %d 不存在或无权使用", templateId))
	}
	ch, err := s.repo.Channel.FindByIdAndScope(ctx, channelId, uid, role)
	if err != nil {
		return err
	}
	if ch == nil {
		return pkg.NewBadRequest(fmt.Sprintf("目标通道 %d 不存在或无权使用", channelId))
	}
	if ch.Type == "prometheus" || ch.Type == "zeus" || ch.Type == "agent" {
		return pkg.NewBadRequest("接入类通道不能作为投递目标")
	}
	return nil
}

func (s *TaskService) Create(ctx context.Context, req *octopus_task.TaskCreateReq, uid, role string) (*models.TaskTimer, error) {
	if err := validator.ValidateTaskName(req.Name); err != nil {
		return nil, err
	}
	if err := validateTaskStatus(req.Status); err != nil {
		return nil, err
	}
	if err := s.validateRefs(ctx, uint(req.GetTemplateId()), uint(req.GetChannelId()), uid, role); err != nil {
		return nil, err
	}

	// JobKey 需全局唯一：秒级时间戳会碰撞，加入 uid + 纳秒
	jobKey := encoding.Sha256(uid + "|" + time.Now().Format(time.RFC3339Nano))[:32]
	task := &models.TaskTimer{
		Name:              req.Name,
		JobKey:            jobKey,
		SpecialData:       req.GetSpecialData(),
		Status:            req.Status,
		HolidayTactics:    req.HolidayTactics,
		TemplateId:        uint(req.GetTemplateId()),
		ChannelId:         uint(req.GetChannelId()),
		Variables:         req.GetVariables(),
		DigestWindowHours: int(req.GetDigestWindowHours()),
		TriggerToken:      pkg.RandomToken(),
		Uid:               uid,
	}

	if err := s.repo.TaskTimer.Create(ctx, task); err != nil {
		return nil, err
	}
	// 调度已委托 zeus task：创建后把接入地址配置到 zeus task 的 HTTP 执行器即可，
	// octopus 不再维护 cron 与进程内调度。
	s.invalidateTokenIndex()
	return task, nil
}

func (s *TaskService) Update(ctx context.Context, req *octopus_task.TaskUpdateReq, uid, role string) error {
	if err := validator.ValidateTaskName(req.GetName()); err != nil {
		return err
	}
	if req.IsSetStatus() {
		if err := validateTaskStatus(req.GetStatus()); err != nil {
			return err
		}
	}
	if err := s.validateRefs(ctx, uint(req.GetTemplateId()), uint(req.GetChannelId()), uid, role); err != nil {
		return err
	}

	existing, err := s.repo.TaskTimer.FindById(ctx, uint(req.ID))
	if err != nil {
		return err
	}
	if existing == nil {
		return servicecommon.ErrNotFound
	}
	if err := servicecommon.CheckScope(existing.Uid, uid, role); err != nil {
		return err
	}

	// 只写显式提供的字段：map 保留零值语义（digest_window_hours 关回 0、
	// variables/special_data 清空），结构体 Updates 会把这些零值静默跳过。
	// TriggerToken / Uid 永不更新（回调地址稳定 + 归属不可转移）。
	fields := map[string]interface{}{}
	if req.IsSetName() {
		fields["name"] = req.GetName()
	}
	if req.IsSetSpecialData() {
		fields["special_data"] = req.GetSpecialData()
	}
	if req.IsSetStatus() {
		fields["status"] = req.GetStatus()
	}
	if req.IsSetHolidayTactics() {
		fields["holiday_tactics"] = req.GetHolidayTactics()
	}
	if req.IsSetTemplateId() {
		fields["template_id"] = uint(req.GetTemplateId())
	}
	if req.IsSetChannelId() {
		fields["channel_id"] = uint(req.GetChannelId())
	}
	if req.IsSetVariables() {
		fields["variables"] = req.GetVariables()
	}
	if req.IsSetDigestWindowHours() {
		fields["digest_window_hours"] = int(req.GetDigestWindowHours())
	}

	if err := s.repo.TaskTimer.UpdateFields(ctx, uint(req.ID), fields); err != nil {
		return err
	}
	s.invalidateTokenIndex()
	return nil
}

func (s *TaskService) Delete(ctx context.Context, id uint, uid, role string) error {
	task, err := s.repo.TaskTimer.FindById(ctx, id)
	if err != nil {
		return err
	}
	if task == nil {
		return servicecommon.ErrNotFound
	}
	if err := servicecommon.CheckScope(task.Uid, uid, role); err != nil {
		return err
	}
	if err := s.repo.TaskTimer.Delete(ctx, task); err != nil {
		return err
	}
	s.invalidateTokenIndex()
	return nil
}

func (s *TaskService) List(ctx context.Context, uid, role string, page, pageSize int, startAt, endAt int64, name, status string) ([]*models.TaskTimer, int64, error) {
	page, pageSize = pkg.NormalizePage(page, pageSize, 10, 200)

	return s.repo.TaskTimer.ListByScope(ctx, uid, role, startAt, endAt, page, pageSize, name, status)
}

func (s *TaskService) Detail(ctx context.Context, id uint, uid, role string) (*models.TaskTimer, error) {
	task, err := s.repo.TaskTimer.FindById(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, servicecommon.ErrNotFound
	}
	if err := servicecommon.CheckScope(task.Uid, uid, role); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *TaskService) BatchDelete(ctx context.Context, ids []uint, uid, role string) error {
	timerTasks, err := s.repo.TaskTimer.FindByIdsAndScope(ctx, ids, uid, role)
	if err != nil {
		return err
	}
	// 只删除 scope 内可见的任务，防止遍历自增 ID 越权删除他人任务
	scoped := make([]uint, 0, len(timerTasks))
	for _, t := range timerTasks {
		scoped = append(scoped, t.ID)
	}
	if len(scoped) == 0 {
		return nil
	}
	if err := s.repo.TaskTimer.DeleteByIds(ctx, scoped); err != nil {
		return err
	}
	s.invalidateTokenIndex()
	return nil
}

// TriggerByID 立即执行指定任务（测试发送按钮），scope 校验后走与 zeus task 回调相同的执行路径
func (s *TaskService) TriggerByID(ctx context.Context, id uint, uid, role string) (bool, error) {
	task, err := s.repo.TaskTimer.FindById(ctx, id)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, servicecommon.ErrNotFound
	}
	if err := servicecommon.CheckScope(task.Uid, uid, role); err != nil {
		return false, err
	}
	return Execute(ctx, task)
}

// GetSendTime 读取任务上次触发时间（Redis，由执行器写入）
func (s *TaskService) GetSendTime(ctx context.Context, jobKey string) (string, error) {
	if infra.Redis == nil {
		return "", nil
	}
	result, err := infra.Redis.Get(ctx, "Send:"+jobKey).Result()
	if err != nil && err.Error() != "redis: nil" {
		return "", err
	}
	return result, nil
}

// BatchGetSendTimes 批量读取上次触发时间
func (s *TaskService) BatchGetSendTimes(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	if infra.Redis == nil || len(keys) == 0 {
		return result, nil
	}
	redisKeys := make([]string, len(keys))
	for i, k := range keys {
		redisKeys[i] = "Send:" + k
	}
	vals, err := infra.Redis.Client().MGet(ctx, redisKeys...).Result()
	if err != nil {
		return result, err
	}
	for i, v := range vals {
		if s, ok := v.(string); ok {
			result[keys[i]] = s
		}
	}
	return result, nil
}

// TriggerByToken 按触发凭证执行任务（zeus task HTTP 执行器回调入口）。
// 使用内存索引 O(1) 查找（sha256(token) 定位，哈希不可逆、不做明文全表比较）；
// 索引首次调用时从 DB 构建，Create/Update/Delete 时失效。
// 停用任务触发返回 ErrNotFound；索引构建/查询失败返回底层错误（不能把 DB
// 故障伪造成 404——否则首次触发恰逢 DB 抖动会缓存空索引，后续全部误 404）。
func (s *TaskService) TriggerByToken(ctx context.Context, token string) (*models.TaskTimer, error) {
	if token == "" {
		return nil, servicecommon.ErrNotFound
	}
	idx, err := s.getTokenIndex(ctx)
	if err != nil {
		return nil, err
	}
	if t, ok := idx[encoding.Sha256(token)]; ok {
		return t, nil
	}
	return nil, servicecommon.ErrNotFound
}

// getTokenIndex 惰性加载 token 索引（首次调用从 DB 全量构建，后续读缓存）
func (s *TaskService) getTokenIndex(ctx context.Context) (map[string]*models.TaskTimer, error) {
	tokenMu.RLock()
	idx := tokenIndex
	tokenMu.RUnlock()
	if idx != nil {
		return idx, nil
	}
	return s.buildTokenIndex(ctx)
}

// buildTokenIndex 全量构建 sha256(token) → task 映射（仅启用任务，跳过空 token）。
// DB 查询失败返回错误且不写缓存——下一次触发会重新尝试，不会把故障固化。
func (s *TaskService) buildTokenIndex(ctx context.Context) (map[string]*models.TaskTimer, error) {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	// double-check：并发场景下可能已被其他 goroutine 构建
	if tokenIndex != nil {
		return tokenIndex, nil
	}
	tasks, err := s.repo.TaskTimer.GetByStatus(ctx, "启用")
	if err != nil {
		return nil, err
	}
	idx := make(map[string]*models.TaskTimer, len(tasks))
	for _, t := range tasks {
		if t.TriggerToken != "" {
			idx[encoding.Sha256(t.TriggerToken)] = t
		}
	}
	tokenIndex = idx
	return idx, nil
}

// invalidateTokenIndex 失效 token 索引（下次 TriggerByToken 时重建）
func (s *TaskService) invalidateTokenIndex() {
	tokenMu.Lock()
	tokenIndex = nil
	tokenMu.Unlock()
}
