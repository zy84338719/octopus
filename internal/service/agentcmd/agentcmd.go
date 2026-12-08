// Package agentcmd agent 会话确认核心（P2 双向闭环的消息侧）：
// IM 双向机器人在群里收到「ok <id>」/「deny <id> 原因」/「done <id>」时更新 agent 会话状态，
// 回执确认结果；指令不匹配时返回 handled=false，交回自动回复模板流程。
// 状态机核心抽为 ApplyConfirm，网页端确认（agentsession service）复用同一迁移语义。
package agentcmd

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/pkg"
)

var log = logx.NewSlogLogger("octopus-agent-cmd")

// Handle 处理一条 IM 文本消息（兼容入口：不校验消息来自哪个机器人通道，
// 仅测试/非 IM 场景使用）。生产 bot 回调走 HandleInChannel。
func Handle(ctx context.Context, repo *repository.RepoContainer, from, text string) (bool, string) {
	return handle(ctx, repo, 0, from, text)
}

// HandleInChannel 处理来自指定机器人通道的 IM 文本消息。channelID 必须出现在
// 会话的 TargetChannelIds（即该会话确实通知过这个机器人），否则按「会话不存在」
// 回执——防止任意 bot 群成员用顺序 ID 确认/拒绝其他租户的会话。
func HandleInChannel(ctx context.Context, repo *repository.RepoContainer, channelID uint, from, text string) (bool, string) {
	return handle(ctx, repo, channelID, from, text)
}

func handle(ctx context.Context, repo *repository.RepoContainer, channelID uint, from, text string) (bool, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return false, ""
	}
	fields := strings.Fields(text)
	cmd := strings.ToLower(fields[0])
	if cmd != "ok" && cmd != "deny" && cmd != "done" {
		return false, ""
	}
	if len(fields) < 2 {
		return true, "用法：ok <会话ID> 确认 / deny <会话ID> 原因 / done <会话ID> 结束"
	}
	id, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || id == 0 {
		return true, "会话 ID 不合法：" + fields[1]
	}
	reason := ""
	if len(fields) > 2 {
		reason = strings.Join(fields[2:], " ")
	}
	msg, err := applyConfirm(ctx, repo, uint(id), cmd, reason, from, channelID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return true, "未找到会话 #" + fields[1] + "（可能已清理或 ID 有误）"
		}
		log.CtxWarnf(ctx, "[AgentCmd] confirm session %d failed: %v", id, err)
		return true, "会话更新失败，请稍后再试"
	}
	return true, msg
}

// ErrSessionNotFound 会话不存在（BizError 404——middleware.Fail 按业务码映射；
// 单例保留 errors.Is 可比性）
var ErrSessionNotFound = pkg.NewNotFound("session not found")

// ErrInvalidAction 非法确认动作（BizError 400）
var ErrInvalidAction = pkg.NewBadRequest("invalid action (ok|deny|done)")

// ApplyConfirm 确认状态机核心（网页按钮路径；归属校验由调用方按 uid 完成）：
// ok → 回到 running；deny → 终结（可带原因）；done → 终结。
// ack 即停提醒；from 写入 AckedBy，动作写入 LastAckAction（agent 侧回传轮询消费）。
// 返回回执文案。
func ApplyConfirm(ctx context.Context, repo *repository.RepoContainer, id uint, action, reason, from string) (string, error) {
	return applyConfirm(ctx, repo, id, action, reason, from, 0)
}

// applyConfirm 状态机内核。channelID != 0（IM 路径）时要求会话确实通知过该
// 机器人通道，否则按不存在处理（不泄露跨租户会话存在性）。
func applyConfirm(ctx context.Context, repo *repository.RepoContainer, id uint, action, reason, from string, channelID uint) (string, error) {
	if action != "ok" && action != "deny" && action != "done" {
		return "", ErrInvalidAction
	}
	sess, err := repo.AgentSess.FindById(ctx, id)
	if err != nil {
		return "", err
	}
	if sess == nil {
		return "", ErrSessionNotFound
	}
	if channelID != 0 && !slices.Contains(sess.TargetChannelIds, channelID) {
		return "", ErrSessionNotFound
	}

	now := time.Now()
	sess.AckedBy = from
	sess.AckedAt = &now
	sess.EscalatedCount = 0 // ack 后停止提醒
	sess.LastEscalatedAt = nil
	// 动作名映射为回传语义：ok=approve（放行/已提供输入）、deny=deny、done=done
	sess.LastAckAction = map[string]string{"ok": "approve", "deny": "deny", "done": "done"}[action]

	switch action {
	case "ok":
		// 允许权限 / 提供输入：会话回到运行态
		sess.State = models.AgentSessionRunning
		sess.ReminderWorthy = false
		if err := repo.AgentSess.Update(ctx, sess); err != nil {
			return "", err
		}
		log.CtxInfof(ctx, "[AgentCmd] session %d approved by %s", id, from)
		return "✅ 已确认会话 #" + strconv.FormatUint(uint64(id), 10) + "（by " + DisplayFrom(from) + "），agent 侧收到你的指令后将继续", nil
	case "deny":
		// 权限/输入被拒绝：会话终结（agent 侧回传见 /api/v2/ext/agent/ack 契约）
		sess.State = models.AgentSessionDone
		sess.ReminderWorthy = false
		if reason != "" {
			sess.AckReason = reason
		}
		if err := repo.AgentSess.Update(ctx, sess); err != nil {
			return "", err
		}
		log.CtxInfof(ctx, "[AgentCmd] session %d denied by %s (reason=%q)", id, from, sess.AckReason)
		reply := "❌ 已拒绝会话 #" + strconv.FormatUint(uint64(id), 10) + "（by " + DisplayFrom(from) + "）"
		if sess.AckReason != "" {
			reply += "，原因：" + sess.AckReason
		}
		return reply, nil
	default: // done
		sess.State = models.AgentSessionDone
		sess.ReminderWorthy = false
		if err := repo.AgentSess.Update(ctx, sess); err != nil {
			return "", err
		}
		return "✔️ 会话 #" + strconv.FormatUint(uint64(id), 10) + " 已结束", nil
	}
}

// DisplayFrom 回执里的操作人展示（空标识显示匿名）
func DisplayFrom(from string) string {
	if from == "" {
		return "匿名"
	}
	return from
}
