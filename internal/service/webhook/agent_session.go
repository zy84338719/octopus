package webhook

import (
	"context"
	"strconv"
	"time"

	"github.com/oekit/gormx"
	"github.com/oekit/gormx/datatypes"
	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/models"
)

var sessionLog = logx.NewSlogLogger("octopus-agent-session")

// upsertAgentSession 把 agent 事件聚合进会话状态机（P2）。
// session_id 为空的通知不入会话（保持无状态渲染扇出）；返回的会话带 ID 供 IM 指令确认引用。
// content 为本次实际发出的渲染内容（提醒重发复用）；被去重抑制时传空串（保留上次内容）。
//
// 并发兜底：session_id 有唯一索引，多节点同时接入同会话事件时双方都可能通过
// 前置 Find 判空——Create 撞唯一索引不视为失败，回表重查后走 Update（口径与
// upsertAlertTicket 一致）。
func (s *WebhookService) upsertAgentSession(ctx context.Context, ch *models.Channel, cfg *models.ChannelConfig,
	payload *AgentNotifyPayload, msg *AgentMessage, content string, targetChannelIDs []uint) *models.AgentSession {

	if payload.SessionID == "" {
		return nil
	}
	repo := s.repo
	now := time.Now()

	sess, err := repo.AgentSess.FindBySessionId(ctx, payload.SessionID)
	if err != nil {
		sessionLog.CtxWarnf(ctx, "[AgentSession] load session %q failed: %v", payload.SessionID, err)
		return nil
	}

	if sess == nil {
		sess = &models.AgentSession{SessionId: payload.SessionID}
		applyAgentSessionFields(sess, ch, cfg, msg, content, now, targetChannelIDs)
		err = repo.AgentSess.Create(ctx, sess)
		if err == nil {
			return sess
		}
		if !gormx.IsUniqueViolation(err) {
			sessionLog.CtxWarnf(ctx, "[AgentSession] save session %q failed: %v", payload.SessionID, err)
			return nil
		}
		// 撞唯一索引：并发方先建会话——回表重查改走更新
		sess, err = repo.AgentSess.FindBySessionId(ctx, payload.SessionID)
		if err != nil || sess == nil {
			if err != nil {
				sessionLog.CtxWarnf(ctx, "[AgentSession] reload session %q failed: %v", payload.SessionID, err)
			}
			return nil
		}
	}
	applyAgentSessionFields(sess, ch, cfg, msg, content, now, targetChannelIDs)
	if err := repo.AgentSess.Update(ctx, sess); err != nil {
		sessionLog.CtxWarnf(ctx, "[AgentSession] save session %q failed: %v", payload.SessionID, err)
		return nil
	}
	return sess
}

// applyAgentSessionFields 把本次事件快照刷进会话（新建与撞键重查更新共用一套字段）。
// 新事件重置确认与提醒计数（done/error 会话收到新事件视为会话延续）。
func applyAgentSessionFields(sess *models.AgentSession, ch *models.Channel, cfg *models.ChannelConfig,
	msg *AgentMessage, content string, now time.Time, targetChannelIDs []uint) {

	state, reminderWorthy := AgentEventState(msg.Event)
	sess.Agent = msg.Agent
	sess.Project = msg.Project
	sess.ProjectName = msg.ProjectName
	sess.Branch = msg.Branch
	sess.ModelName = msg.Model
	sess.State = state
	sess.ReminderWorthy = reminderWorthy
	sess.Priority = msg.Priority
	sess.LastEvent = msg.Event
	sess.LastEventAt = now
	if content != "" {
		sess.LastMessage = content
	}
	sess.TargetChannelIds = datatypes.JSONSlice[uint](targetChannelIDs)
	sess.EscalateChannelIds = datatypes.JSONSlice[uint](cfg.EscalateChannels)
	sess.EscalateAfterMin = cfg.EscalateAfterMin
	sess.EscalateMax = cfg.EscalateMax
	if sess.EscalateMax <= 0 {
		sess.EscalateMax = 3
	}
	sess.AckedBy = ""
	sess.AckedAt = nil
	sess.AckReason = ""
	sess.EscalatedCount = 0
	sess.LastEscalatedAt = nil
	sess.Uid = ch.Uid
	sess.TeamId = ch.TeamId
}

// agentAckHint 待确认通知的 IM 指令提示行（追加在渲染内容之后）
func agentAckHint(sess *models.AgentSession) string {
	if sess == nil || !sess.ReminderWorthy {
		return ""
	}
	return "\n\n✅ 回复「ok " + strconv.Itoa(int(sess.ID)) + "」确认 / ❌ 回复「deny " + strconv.Itoa(int(sess.ID)) + " 原因」拒绝"
}
