package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/oekit/concurrency/breaker"
	"github.com/oekit/concurrency/fanout"
	"github.com/oekit/concurrency/loop"
	"github.com/oekit/concurrency/retry"
	"github.com/oekit/gormx"
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
)

var outboxLog = logx.NewSlogLogger("octopus-outbox")

// outbox worker 默认参数
const (
	defaultWorkerInterval = 2 * time.Second
	defaultWorkerBatch    = 50
	defaultMaxRetries     = 3
	// sending 行超过该时长仍未回写视为节点崩溃残留，放回 pending（多节点部署下留足裕量）
	defaultStaleSendingAfter = 5 * time.Minute
	// 单次投递尝试的超时，防止慢通道拖住整个 worker
	sendAttemptTimeout = 30 * time.Second
)

// OutboxWorker 异步投递 worker：消费 send_log 中 status=pending 的行，
// 认领（pending→sending CAS）→ 调适配器发送 → 回写结果；可重试失败按 next_retry_at 退避重发，
// 重试耗尽或不可重试失败后按通道配置的 fallback_channel_ids 降级投递（只降级一层）。
type OutboxWorker struct {
	repo     *repository.RepoContainer
	Interval time.Duration
	Batch    int
	// MaxRetries 单条消息的最大重试次数（总尝试 = 1 + MaxRetries）
	MaxRetries int
	StaleAfter time.Duration
	// LogRetentionDays send_log 保留天数：>0 时每小时批量清理超期终态行（默认 0 = 永久保留）
	LogRetentionDays int
	// InboxRetentionDays inbox_item 保留天数：>0 时清理超期「已消化且已读」行（默认 0 = 永久保留）
	InboxRetentionDays int
	// AgentSessionRetentionDays agent_session 保留天数：>0 时清理超期终态（done/error）会话（默认 0）
	AgentSessionRetentionDays int
	// AlertTicketRetentionDays alert_ticket 保留天数：>0 时清理超期 resolved 工单（默认 0）
	AlertTicketRetentionDays int

	lastLogSweep time.Time
	// lastGaugeSync 观测 gauges 上次同步时刻（gaugeSyncInterval 节流，查询失败静默）
	lastGaugeSync time.Time
	// lastEscalateSync 升级/提醒巡检上次执行时刻（EscalateInterval>0 时节流；0=每 tick 执行）
	lastEscalateSync time.Time
	// EscalateInterval 升级巡检节流间隔（装配层 opt-in：升级语义是分钟级，2s tick 逐轮扫表
	// 是纯负担；默认 0 保持每 tick——测试直接驱动 Tick 的既有语义不变）
	EscalateInterval time.Duration
}

// NewOutboxWorker 创建 worker（svc 装配后调用 Run 启动）
func NewOutboxWorker(repo *repository.RepoContainer) *OutboxWorker {
	initEngineMetrics()
	return &OutboxWorker{
		repo:       repo,
		Interval:   defaultWorkerInterval,
		Batch:      defaultWorkerBatch,
		MaxRetries: defaultMaxRetries,
		StaleAfter: defaultStaleSendingAfter,
	}
}

// Run 启动 worker 主循环（阻塞；ctx 取消后在飞轮次跑完即退出）。
//
// 循环语义收编 loop.Run 的 IntervalAfterCompletion 模式（concurrency#140 落地，
// v0.25.0）：Tick 完成（含单轮 panic 收编）后再等 Interval，「轮次间隔 ≥
// Interval」由库构造保证——此前在 Supervise 里手搓的「fn + timer select」
// 形态下线（fn 永不返 error，Supervise 的重启/退避语义闲置，只用到了 panic
// 收编；loop.Run 的 RunSafe 收编 + 排水契约正是该语义的库侧单源）。
func (w *OutboxWorker) Run(ctx context.Context) {
	l := loop.Run(ctx, loop.Config{
		Interval:     w.Interval,
		IntervalMode: loop.IntervalAfterCompletion,
		Name:         "octopus-outbox",
	}, func(c context.Context) { w.Tick(c) })
	<-l.Done() // Run 对外契约：阻塞至 ctx 取消；库侧排水保证在飞轮次收尾
}

// Tick 执行一轮消费（恢复陈旧行 → 认领 pending → 逐条投递 → 升级/提醒巡检）。
// 导出供测试与运维手动驱动。
func (w *OutboxWorker) Tick(ctx context.Context) {
	now := time.Now()

	// 1. 崩溃恢复：卡死在 sending 的陈旧行放回队列
	if n, err := w.repo.SendLog.RequeueStaleSending(ctx, now.Add(-w.StaleAfter)); err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] requeue stale sending failed: %v", err)
	} else if n > 0 {
		outboxLog.CtxInfof(ctx, "[Outbox] requeued %d stale sending rows", n)
	}

	// 2. 取到期 pending 行并认领投递
	ids, err := w.repo.SendLog.FindPendingIds(ctx, w.Batch, now)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] find pending failed: %v", err)
	} else if len(ids) > 0 {
		claimed, err := w.repo.SendLog.ClaimPending(ctx, ids, hostname())
		if err != nil {
			outboxLog.CtxWarnf(ctx, "[Outbox] claim pending failed: %v", err)
		}
		w.deliverRows(ctx, claimed)
	}

	// 3. 升级/提醒巡检：firing 告警工单与待确认 agent 会话到期重发
	//    （无论本轮是否有投递都执行——空闲期也要发现到期工单）
	w.checkEscalations(ctx)

	// 4. send_log 保留期清扫（配置开启时，每小时至多一轮）
	w.sweepExpired(ctx)

	w.updateQueueGauges(ctx)
}

// gaugeSyncInterval 运维 gauges 同步节奏（纯观测查询，不必随 tick 每轮空转——
// 每轮 5 个 COUNT/SCAN 查询在空闲期是纯 DB 负担，30s 的指标粒度对 gauge 足够）
const gaugeSyncInterval = 30 * time.Second

// updateQueueGauges 刷新队列深度与运维总览指标（30s 节流）
func (w *OutboxWorker) updateQueueGauges(ctx context.Context) {
	if !w.lastGaugeSync.IsZero() && time.Since(w.lastGaugeSync) < gaugeSyncInterval {
		return
	}
	w.lastGaugeSync = time.Now()
	counts, err := w.repo.SendLog.CountByStatus(ctx, []string{models.SendStatusPending, models.SendStatusSending})
	if err != nil {
		return
	}
	metricOutboxPending.Set(float64(counts[models.SendStatusPending]))
	metricOutboxInflight.Set(float64(counts[models.SendStatusSending]))

	// 运维总览 gauges（随 tick 刷新；查询失败静默，指标滞后优于报错噪音）
	if tickets, err := w.repo.AlertTicket.FindFiringWithEscalation(ctx); err == nil {
		metricTicketsFiring.Set(float64(len(tickets)))
	}
	if sessions, err := w.repo.AgentSess.FindDueForReminder(ctx); err == nil {
		metricSessionsWaiting.Set(float64(len(sessions)))
	}
	if unread, err := w.repo.Inbox.UnreadCountAll(ctx); err == nil {
		metricInboxUnread.Set(float64(unread))
	}
}

// deliverRows 并发投递已认领行（上限 sendFanoutConcurrency，与同步路径共用）。
//   - 吞吐：单条最坏 30s（sendAttemptTimeout），串行 Batch=50 最坏拖 25 分钟、
//     告警风暴期持续积压；并发后慢通道只占一个 worker 槽位。
//   - 隔离：逐项失败（含 panic 收编）经 WithOnItemError 钩子（concurrency#146，
//     调用方 goroutine 同步、不并发）当场落业务终态——毒丸行不会经 stale 回收
//     无限循环；内层 defer recover 抢先于库收编的旧样板下线（库的 PanicError
//     通道回归单源）。
func (w *OutboxWorker) deliverRows(ctx context.Context, ids []uint) {
	if len(ids) == 0 {
		return
	}
	_, fanErr := fanout.Map(ctx, ids, sendFanoutConcurrency, func(ctx context.Context, id uint) (struct{}, error) {
		w.deliver(ctx, id)
		return struct{}{}, nil
	}, fanout.WithOnItemError(func(i int, err error) {
		if errors.Is(err, context.Canceled) {
			return // 未启动项（停机取消）：行留队列，stale 回收兜底，不标终态
		}
		id := ids[i]
		outboxLog.CtxErrorf(ctx, "[Outbox] deliver send_log[%d] failed: %v", id, err)
		_ = w.repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusFailed,
			fmt.Sprintf("deliver failed: %v", err), 0, 0, 0, nil)
	}))
	if fe, ok := fanErr.(*fanout.Error); ok {
		for _, it := range fe.Failed {
			outboxLog.CtxWarnf(ctx, "[Outbox] deliver slot[%d] failed: %v", ids[it.Index], it.Err)
		}
	}
}

// deliver 处理一条已认领的消息（发送一次尝试；重试/降级决策见内注释）
func (w *OutboxWorker) deliver(ctx context.Context, id uint) {
	repo := w.repo
	sendLog, err := repo.SendLog.FindById(ctx, id)
	if err != nil || sendLog == nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] load send_log[%d] failed: %v", id, err)
		return
	}

	ch, err := repo.Channel.FindById(ctx, sendLog.ChannelId)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] load channel[%d] failed: %v", sendLog.ChannelId, err)
		// DB 瞬时故障：未耗尽重试次数则放回队列稍后再试，否则终态失败
		if sendLog.RetryCount < w.MaxRetries {
			_ = w.reschedule(ctx, sendLog, 0, "channel query failed: "+err.Error(), 0, 0)
		} else {
			_ = repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusFailed, "channel query failed: "+err.Error(), 0,
				0, sendLog.RetryCount, nil)
		}
		return
	}

	start := time.Now()
	fail := func(sendErr error, statusCode int, retryAfter time.Duration) {
		outboxLog.CtxWarnf(ctx, "[Outbox] send_log[%d] channel[%d] failed: %s", id, sendLog.ChannelId, sendErr.Error())
		w.rescheduleOrFinalize(ctx, sendLog, ch, sendErr, statusCode, time.Since(start).Milliseconds(), retryAfter)
	}

	if ch == nil {
		// 通道已被删除：终态失败，不降级（目标不存在，降级到别处可能违背原意）
		_ = repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusFailed, "channel not found", 0,
			time.Since(start).Milliseconds(), sendLog.RetryCount, nil)
		return
	}
	if ch.Status != 1 {
		// 通道被停用：终态失败并按配置降级
		_ = repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusFailed, "channel disabled", 0,
			time.Since(start).Milliseconds(), sendLog.RetryCount, nil)
		w.maybeFallback(ctx, sendLog, ch)
		return
	}

	if err := ch.DecryptSensitive(); err != nil {
		fail(fmt.Errorf("decrypt channel config failed: %w", err), 0, 0)
		return
	}
	adp, ok := adapter.GetChannelAdapter(ch.Type)
	if !ok {
		fail(fmt.Errorf("no adapter for channel type: %s", ch.Type), 0, 0)
		return
	}

	attemptCtx, cancel := context.WithTimeout(ctx, sendAttemptTimeout)
	defer cancel()
	outboxLog.CtxInfof(ctx, "[Outbox] sending send_log[%d] to channel[%d] %s (type=%s, retry=%d)",
		id, ch.ID, ch.Name, ch.Type, sendLog.RetryCount)
	result, sendErr := sendOnce(attemptCtx, adp, ch, sendLog.Payload, sendLog.MsgType)
	duration := time.Since(start).Milliseconds()

	statusCode := 0
	retryAfter := time.Duration(0)
	if result != nil {
		statusCode = result.StatusCode
		retryAfter = result.RetryAfter
	}
	if sendErr == nil {
		_ = repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusSuccess, "", statusCode, duration,
			sendLog.RetryCount, nil)
		observeSendResult(ch.Type, models.SendStatusSuccess, float64(duration)/1000)
		return
	}
	// 熔断拒绝不是一次真实投递失败（没有 HTTP 交互）：按冷却节奏顺延，
	// 避免在开闸期把重试预算烧光（重试次数照常累计，防永久 pending 堆积）
	if errors.Is(sendErr, breaker.ErrCircuitOpen) {
		if !w.rescheduleAfter(ctx, sendLog, breakerRetryDefer, duration, sendErr.Error(), statusCode) {
			_ = repo.SendLog.UpdateSendResult(ctx, id, models.SendStatusFailed, sendErr.Error(), statusCode,
				duration, sendLog.RetryCount, nil)
		}
		return
	}
	fail(sendErr, statusCode, retryAfter)
}

// rescheduleOrFinalize 失败决策：可重试且未耗尽 → 放回 pending 按 next_retry_at 退避；
// 否则终态 failed，并按通道配置尝试降级投递。分类用真实错误（身份/哨兵可
// errors.Is 透传），落库用其文案。retryAfter 为服务端退避建议（0=未提供）。
func (w *OutboxWorker) rescheduleOrFinalize(ctx context.Context, sendLog *models.SendLog, ch *models.Channel, sendErr error, statusCode int, durationMs int64, retryAfter time.Duration) {
	if ch != nil && IsRetryableSendError(statusCode, sendErr) && sendLog.RetryCount < w.MaxRetries {
		if w.reschedule(ctx, sendLog, durationMs, sendErr.Error(), statusCode, retryAfter) {
			return
		}
	}
	_ = w.repo.SendLog.UpdateSendResult(ctx, sendLog.ID, models.SendStatusFailed, sendErr.Error(), statusCode,
		durationMs, sendLog.RetryCount, nil)
	if ch != nil {
		observeSendResult(ch.Type, models.SendStatusFailed, float64(durationMs)/1000)
		w.maybeFallback(ctx, sendLog, ch)
	}
}

// reschedule 放回 pending 并设置下次重试时间（退避序列见 outboxRetryConfig，
// 预计算委托 retry.Backoff——attempt 从 1 起计，RetryCount 从 0 起计）。
// retryAfter > 0 时改走 retry.Delay + DelayHint：服务端建议优先（MaxDelay=
// retryHintMaxDelay 封顶），而不是拍脑袋按指数退避重打限流窗口。
func (w *OutboxWorker) reschedule(ctx context.Context, sendLog *models.SendLog, durationMs int64, errMsg string, statusCode int, retryAfter time.Duration) bool {
	attempt := sendLog.RetryCount + 1
	delay := retry.Backoff(outboxRetryConfig, attempt)
	if retryAfter > 0 {
		delay = retry.Delay(outboxHintRetryConfig, attempt, retryAfterHint{d: retryAfter})
	}
	return w.rescheduleAfter(ctx, sendLog, delay, durationMs, errMsg, statusCode)
}

// rescheduleAfter 与 reschedule 相同，但下次重试时间由调用方给出
// （熔断冷却顺延等不想按标准退避走的场景）
func (w *OutboxWorker) rescheduleAfter(ctx context.Context, sendLog *models.SendLog, delay time.Duration, durationMs int64, errMsg string, statusCode int) bool {
	next := time.Now().Add(delay)
	err := w.repo.SendLog.UpdateSendResult(ctx, sendLog.ID, models.SendStatusPending, errMsg, statusCode,
		durationMs, sendLog.RetryCount+1, &next)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] reschedule send_log[%d] failed: %v", sendLog.ID, err)
		return false
	}
	return true
}

// maybeFallback 重试耗尽后的降级投递：把消息排入通道配置的 fallback_channel_ids。
// 只降级一层（降级消息本身再失败不再二次降级），且跳过失败通道自身与幂等键已投递过的通道。
func (w *OutboxWorker) maybeFallback(ctx context.Context, sendLog *models.SendLog, ch *models.Channel) {
	if sendLog.FallbackFrom != 0 {
		return
	}
	cfg, err := ch.ParseConfig()
	if err != nil || len(cfg.FallbackChannelIds) == 0 {
		return
	}
	fallbackIds := make([]uint, 0, len(cfg.FallbackChannelIds))
	for _, fid := range cfg.FallbackChannelIds {
		if fid == 0 || fid == ch.ID {
			continue
		}
		fallbackIds = append(fallbackIds, fid)
	}
	if len(fallbackIds) == 0 {
		return
	}
	key := ""
	if sendLog.IdempotencyKey != nil {
		key = *sendLog.IdempotencyKey
	}
	queued, _, err := w.Enqueue(ctx, fallbackIds, sendLog.Payload, sendLog.MsgType, sendLog.TemplateId,
		sendLog.Uid, sendLog.TeamId, key, ch.ID)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] fallback enqueue for channel[%d] failed: %v", ch.ID, err)
		return
	}
	if queued > 0 {
		outboxLog.CtxInfof(ctx, "[Outbox] channel[%d] failed, fell back to %d channel(s)", ch.ID, queued)
	}
}

// channelNames 批量载入通道名（id → name；查询失败返回空表——名字缺失只影响展示，不阻断投递）
func (w *OutboxWorker) channelNames(ctx context.Context, ids []uint) map[uint]string {
	names := make(map[uint]string, len(ids))
	chs, err := w.repo.Channel.FindByIDs(ctx, ids)
	if err != nil {
		outboxLog.CtxWarnf(ctx, "[Outbox] batch load channel names failed: %v", err)
		return names
	}
	for _, ch := range chs {
		names[ch.ID] = ch.Name
	}
	return names
}

// Enqueue 把一条待发送消息排入 outbox（每个目标通道一行 pending send_log）。
// 幂等键非空时跳过已投递过的通道；全部已投递则 duplicated=true。
// fallbackFrom 非 0 标记降级投递（该行不再二次降级）。
func (w *OutboxWorker) Enqueue(ctx context.Context, targetIds []uint, content, msgType string, templateId uint,
	uid, teamId, idemKey string, fallbackFrom uint) (queued int, duplicated bool, err error) {

	if len(targetIds) == 0 {
		return 0, false, nil
	}

	// 幂等预检：跳过幂等键已覆盖的通道
	if idemKey != "" {
		existing, err := w.repo.SendLog.FindByIdempotencyKey(ctx, idemKey)
		if err != nil {
			return 0, false, err
		}
		covered := make(map[uint]bool, len(existing))
		for _, lg := range existing {
			covered[lg.ChannelId] = true
		}
		rest := make([]uint, 0, len(targetIds))
		for _, id := range targetIds {
			if !covered[id] {
				rest = append(rest, id)
			}
		}
		if len(rest) == 0 && len(targetIds) > 0 {
			return 0, true, nil
		}
		targetIds = rest
	}

	// 行上带通道名：发送历史按名可查（异步行此前不填，列表通道名列空白）。
	// 批量一次载入（此前逐行 FindById——fallback/升级重发多通道时 N 次查询收敛为 1 次）
	names := w.channelNames(ctx, targetIds)

	for _, channelId := range targetIds {
		row := &models.SendLog{
			Status:       models.SendStatusPending,
			Payload:      content,
			MsgType:      msgType,
			TemplateId:   templateId,
			ChannelId:    channelId,
			ChannelName:  names[channelId],
			Uid:          uid,
			TeamId:       teamId,
			FallbackFrom: fallbackFrom,
		}
		if idemKey != "" {
			row.IdempotencyKey = &idemKey
		}
		if err := w.repo.SendLog.Create(ctx, row); err != nil {
			// 并发下同 (幂等键, 通道) 撞唯一索引：视为已投递，跳过
			// （三方言判据收编于 gormx.IsUniqueViolation，含 gorm.ErrDuplicatedKey）
			if gormx.IsUniqueViolation(err) {
				continue
			}
			return queued, false, err
		}
		queued++
	}
	return queued, false, nil
}
