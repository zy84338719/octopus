package engine

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/oekit/concurrency/fanout"
	"github.com/oekit/concurrency/retry"
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/pkg"
)

var log = logx.NewSlogLogger("octopus")

// hostname 返回当前节点主机名（send_log 记录用）
func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}

// ChannelDispatcher 通道分发器 — 统一的消息发送入口（同步路径：带限流与内联重试）
type ChannelDispatcher struct {
	repo     *repository.RepoContainer
	renderer *TemplateRenderer
}

// NewChannelDispatcher 创建通道分发器
func NewChannelDispatcher(repo *repository.RepoContainer) *ChannelDispatcher {
	initEngineMetrics()
	return &ChannelDispatcher{
		repo:     repo,
		renderer: NewTemplateRenderer(),
	}
}

// SendRequest 统一发送请求
type SendRequest struct {
	TemplateId uint              `json:"template_id"`
	ChannelIds []uint            `json:"channel_ids"`
	Variables  map[string]string `json:"variables"`
	MsgType    string            `json:"msg_type"`
	Content    string            `json:"content"` // 直接内容（不使用模板时）
	// IdempotencyKey 幂等键（调用方 Idempotency-Key 头）；非空时已投递过的通道直接回放上次结果
	IdempotencyKey string `json:"-"`
	Uid            string `json:"-"`
	TeamId         string `json:"-"`
	Role           string `json:"-"`
}

// SendResult 单个通道的发送结果
type SendResult struct {
	ChannelId   uint   `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Status      string `json:"status"` // success | failed
	Error       string `json:"error,omitempty"`
	Duration    int64  `json:"duration"` // 毫秒
	StatusCode  int    `json:"status_code"`
	RetryCount  int    `json:"retry_count"` // 实际重试次数（总尝试 = 1 + RetryCount）
}

// SendResponse 统一发送响应
type SendResponse struct {
	Results    []*SendResult `json:"results"`
	Total      int           `json:"total"`
	Success    int           `json:"success"`
	Failed     int           `json:"failed"`
	Duplicated bool          `json:"duplicated"` // 幂等键命中：部分/全部通道回放了上次结果
}

// sendFanoutConcurrency Dispatch 并发投递的通道并发上限
const sendFanoutConcurrency = 8

// sendMeta 本次发送的溯源信息（写入 send_log）
type sendMeta struct {
	templateName string
	templateId   uint
	msgType      string
	idemKey      string
}

// Dispatch 执行统一发送
func (d *ChannelDispatcher) Dispatch(ctx context.Context, req *SendRequest) (*SendResponse, error) {
	repo := d.repo

	content, templateName, err := d.resolveSendContent(ctx, repo, req)
	if err != nil {
		return nil, err
	}

	meta := sendMeta{templateName: templateName, templateId: req.TemplateId, msgType: req.MsgType, idemKey: req.IdempotencyKey}

	response := &SendResponse{
		Results: make([]*SendResult, 0, len(req.ChannelIds)),
		Total:   len(req.ChannelIds),
	}

	// 幂等预检：键已覆盖（终态成功/失败）的通道直接回放上次结果，只补发未覆盖的通道
	pendingChannelIds := req.ChannelIds
	if req.IdempotencyKey != "" {
		pendingChannelIds, err = replayCoveredChannels(ctx, repo, req, response)
		if err != nil {
			return nil, err
		}
	}

	// 并发投递：通道间互不阻塞（限流/熔断/send_log 均按通道键控），多通道延迟从
	// 「各通道之和」收敛为「最慢单通道」。fanout.Map 结果按输入序返回，单项 panic
	// 被引擎收编为该项失败、不牵连其余通道（并发上限防通道数异常时的 goroutine 突刺）。
	results, fanErr := fanout.Map(ctx, pendingChannelIds, sendFanoutConcurrency,
		func(ctx context.Context, channelId uint) (*SendResult, error) {
			return d.sendToChannel(ctx, repo, channelId, content, meta, req.Uid, req.Role), nil
		})
	itemErrs := map[int]string{}
	if fe, ok := fanErr.(*fanout.Error); ok {
		for _, it := range fe.Failed {
			itemErrs[it.Index] = it.Err.Error()
			log.CtxWarnf(ctx, "[Dispatcher] channel send panic recovered: index=%d err=%v", it.Index, it.Err)
		}
	}
	for i, channelId := range pendingChannelIds {
		result := results[i]
		if result == nil {
			// fanout 收编的 panic 项：合成失败结果行，保住「每通道必有结果」的响应契约
			result = &SendResult{
				ChannelId: channelId,
				Status:    models.SendStatusFailed,
				Error:     itemErrs[i],
			}
			if result.Error == "" {
				result.Error = "internal send error"
			}
		}
		response.Results = append(response.Results, result)
		if result.Status == models.SendStatusSuccess {
			response.Success++
		} else {
			response.Failed++
		}
	}

	return response, nil
}

// resolveSendContent 解析发送内容：模板渲染（校验变量 + 应用默认值）或直接内容，二者必有其一。
// 用户输入类错误（模板不存在/变量不合规/模板语法错）返回 pkg BizError——middleware.Fail
// 按业务码映射（404/400），不再以 500 internal error 透出。
func (d *ChannelDispatcher) resolveSendContent(ctx context.Context, repo *repository.RepoContainer, req *SendRequest) (content, templateName string, err error) {
	if req.TemplateId > 0 {
		// 模板读按调用者 scope（内置模板可读）：跨租户 templateId 不能被渲染后
		// 投递到自己的通道（否则可窃取他人模板内容）。
		tmpl, err := repo.MsgTemplate.FindByIdAndScopeOrBuiltin(ctx, req.TemplateId, req.Uid, req.Role)
		if err != nil {
			return "", "", fmt.Errorf("query template failed: %w", err)
		}
		if tmpl == nil {
			return "", "", pkg.NewNotFound(fmt.Sprintf("template not found: id=%d", req.TemplateId))
		}
		if err := d.renderer.Validate(tmpl.Variables, req.Variables); err != nil {
			return "", "", fmt.Errorf("variable validation failed: %w", err)
		}
		renderVars := d.renderer.ApplyDefaults(tmpl.Variables, req.Variables)
		content, err := d.renderer.Render(tmpl.TemplateContent, renderVars)
		if err != nil {
			return "", "", pkg.NewBadRequest(fmt.Sprintf("render template failed: %v", err))
		}
		return content, tmpl.Name, nil
	}
	if req.Content != "" {
		return req.Content, "", nil
	}
	return "", "", pkg.NewBadRequest("either template_id or content is required")
}

// replayCoveredChannels 幂等回放：该幂等键下已到终态（success/failed）的通道把上次结果
// 计入 response（并标记 Duplicated），返回仍需真实发送的通道 ID 列表
func replayCoveredChannels(ctx context.Context, repo *repository.RepoContainer, req *SendRequest, response *SendResponse) ([]uint, error) {
	existing, err := repo.SendLog.FindByIdempotencyKey(ctx, req.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("idempotency check failed: %w", err)
	}
	latest := make(map[uint]*models.SendLog, len(existing))
	for _, lg := range existing {
		latest[lg.ChannelId] = lg // ASC 遍历，保留最新一条
	}
	pending := make([]uint, 0, len(req.ChannelIds))
	for _, channelId := range req.ChannelIds {
		lg, ok := latest[channelId]
		if !ok || (lg.Status != models.SendStatusSuccess && lg.Status != models.SendStatusFailed) {
			pending = append(pending, channelId)
			continue
		}
		response.Results = append(response.Results, replayResult(lg))
		if lg.Status == models.SendStatusSuccess {
			response.Success++
		} else {
			response.Failed++
		}
		response.Duplicated = true
	}
	return pending, nil
}

// replayResult 从既有 send_log 回放某通道的上次发送结果
func replayResult(lg *models.SendLog) *SendResult {
	return &SendResult{
		ChannelId:   lg.ChannelId,
		ChannelName: lg.ChannelName,
		Status:      lg.Status,
		Error:       lg.ErrorMsg,
		Duration:    lg.Duration,
		StatusCode:  lg.StatusCode,
		RetryCount:  lg.RetryCount,
	}
}

// SendQuick 快速发送（不使用模板）
func (d *ChannelDispatcher) SendQuick(ctx context.Context, channelId uint, content string, msgType string, uid, role string) (*SendResult, error) {
	result := d.sendToChannel(ctx, d.repo, channelId, content, sendMeta{msgType: msgType}, uid, role)
	return result, nil
}

// sendToChannel 同步发送到单个通道：限流配额 + 内联重试退避（429/5xx/网络错误重试，4xx 不重试）。
// 交互式调用路径：不做降级投递（调用方从结果里自行感知失败），降级只在无人值守的 outbox 路径生效。
func (d *ChannelDispatcher) sendToChannel(ctx context.Context, repo *repository.RepoContainer, channelId uint, content string, meta sendMeta, uid, role string) *SendResult {
	start := time.Now()
	result := &SendResult{
		ChannelId: channelId,
	}
	// fail 统一失败出口：置状态/耗时 → 记日志 → 返回（ch 在各失败点持有当时的已知值）
	var ch *models.Channel
	fail := func(err error) *SendResult {
		result.Status = models.SendStatusFailed
		result.Error = err.Error()
		result.Duration = time.Since(start).Milliseconds()
		d.logChannelSend(ctx, ch, nil, channelId, content, result, meta)
		return result
	}

	// 查找通道
	ch, err := repo.Channel.FindByIdAndScope(ctx, channelId, uid, role)
	if err != nil || ch == nil {
		if err == nil {
			return fail(fmt.Errorf("channel not found"))
		}
		return fail(fmt.Errorf("query channel failed: %w", err))
	}
	result.ChannelName = ch.Name

	// 解密通道配置
	if err := ch.DecryptSensitive(); err != nil {
		return fail(fmt.Errorf("decrypt channel config failed: %w", err))
	}

	// 获取适配器
	adp, ok := adapter.GetChannelAdapter(ch.Type)
	if !ok {
		return fail(fmt.Errorf("no adapter for channel type: %s", ch.Type))
	}

	// 发送（带限流与重试）
	log.CtxInfof(ctx, "[Dispatcher] sending to channel[%d] %s (type=%s)", channelId, ch.Name, ch.Type)
	lastResult, attempts, lastErr := sendWithRetry(ctx, adp, ch, content, meta.msgType)

	result.Duration = time.Since(start).Milliseconds()
	result.RetryCount = attempts - 1
	if lastResult != nil {
		result.StatusCode = lastResult.StatusCode
	}
	if lastErr != nil {
		result.Status = models.SendStatusFailed
		result.Error = lastErr.Error()
	} else {
		result.Status = models.SendStatusSuccess
	}
	observeSendResult(ch.Type, result.Status, float64(result.Duration)/1000)

	// 记录发送日志
	d.logChannelSend(ctx, ch, lastResult, channelId, content, result, meta)

	return result
}

// sendWithRetry 同步内联重试：可重试错误（429/5xx/网络）按退避序列重试，
// 4xx 业务拒绝立即返回；调用方取消（ctx.Done）以取消错误收尾。
// 返回最后一次尝试结果（含其 statusCode）、实际尝试次数与最终错误。
//
// 退避/重试的门控交给 oekit concurrency/retry（指数退避 + 可重试判定 +
// ctx 取消感知只有一份实现）；失败时最后一次尝试的伴生结果经
// retry.WithDetail 装进错误链（concurrency#138 的 DetailError 面——
// 替代此前跨闭包共享 lastResult 的样板），调用方以 retry.Detail 提取。
func sendWithRetry(ctx context.Context, adp adapter.ChannelAdapter, ch *models.Channel, content, msgType string) (*adapter.ChannelSendResult, int, error) {
	var attempts int
	err := retry.Do(ctx, retry.Config{
		Attempts:    maxSyncRetries + 1,
		Delay:       retryBaseDelay,
		MaxDelay:    retryMaxDelay,
		Exponential: true,
		// 服务端退避建议优先（concurrency v0.43.0 DelayHint 契约）：适配器把
		// 429/503 的 Retry-After 解析进结果，这里从错误链伴生结果取回，避免
		// 固定指数退避把「等 60s」打成「500ms 后重打限流窗口」。
		DelayHint: func(sendErr error) (time.Duration, bool) {
			if res, ok := retry.Detail[*adapter.ChannelSendResult](sendErr); ok && res != nil && res.RetryAfter > 0 {
				return res.RetryAfter, true
			}
			return 0, false
		},
		Retryable: func(sendErr error) bool {
			statusCode := 0
			if res, ok := retry.Detail[*adapter.ChannelSendResult](sendErr); ok && res != nil {
				statusCode = res.StatusCode
			}
			// 熔断开闸哨兵判定在 IsRetryableSendError 内（#377 口径单源）：
			// 开闸期同步路径快速失败，outbox 路径按 30s 顺延（outbox.deliver）
			return IsRetryableSendError(statusCode, sendErr)
		},
	}, func(attempt int) error {
		attempts = attempt
		if attempt > 1 {
			observeRetryAttempt(ch.Type, ch.ID)
			log.CtxInfof(ctx, "[Dispatcher] retrying channel[%d] (attempt=%d/%d)", ch.ID, attempt, maxSyncRetries+1)
		}
		res, sendErr := sendOnce(ctx, adp, ch, content, msgType)
		return retry.WithDetail(sendErr, res)
	})
	// 失败时从错误链提取最后一次尝试的伴生结果（res 可能 nil）
	lastResult, _ := retry.Detail[*adapter.ChannelSendResult](err)
	return lastResult, attempts, err
}

// logChannelSend 记录通道发送日志
func (d *ChannelDispatcher) logChannelSend(ctx context.Context, ch *models.Channel, adpResult *adapter.ChannelSendResult, channelId uint, content string, result *SendResult, meta sendMeta) {
	sendLog := &models.SendLog{
		Status:      result.Status,
		ErrorMsg:    result.Error,
		Payload:     content,
		MsgType:     meta.msgType,
		NodeId:      hostname(),
		WebhookUrl:  "",
		RequestBody: content,
		StatusCode:  result.StatusCode,
		Duration:    result.Duration,
		RetryCount:  result.RetryCount,
		TemplateId:  meta.templateId,
	}
	if adpResult != nil {
		sendLog.ResponseBody = adpResult.ResponseBody
	}
	if meta.idemKey != "" {
		sendLog.IdempotencyKey = &meta.idemKey
	}

	if ch != nil {
		sendLog.ChannelId = ch.ID
		sendLog.ChannelName = ch.Name
		sendLog.Uid = ch.Uid
		sendLog.TeamId = ch.TeamId

		// webhook 类型填充 PlatformType 和 WebhookUrl
		if ch.Type == "webhook" {
			cfg, _ := ch.ParseConfig()
			if cfg != nil {
				sendLog.PlatformType = cfg.BotTypeId
				if cfg.WebhookUrl != "" {
					sendLog.WebhookUrl = cfg.WebhookUrl
				}
			}
		}
	} else {
		sendLog.ChannelId = channelId
	}

	if logErr := d.repo.SendLog.Create(ctx, sendLog); logErr != nil {
		log.CtxWarnf(ctx, "[Dispatcher] record send_log failed: %v", logErr)
	}
}
