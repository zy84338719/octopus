// Package agentsession 智能体会话查询与确认（P2 收尾）：供管理端可视化待确认会话。
// 会话的写入/状态迁移在 webhook 接入链路；确认动作复用 agentcmd.ApplyConfirm
// 状态机（IM 指令与网页按钮同一迁移语义）。
package agentsession

import (
	"context"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/agentcmd"
	"github.com/zy84338719/octopus/pkg"
)

// Service 会话查询服务
type Service struct {
	repo *repository.RepoContainer
}

func NewService() *Service {
	return &Service{repo: repository.Default}
}

// List 按 agent/state/priority 过滤 + 分页（按 last_event_at 倒序；非 admin 仅本人）
func (s *Service) List(ctx context.Context, agent, state, priority string, page, pageSize int, uid, role string) ([]*models.AgentSession, int64, error) {
	page, pageSize = pkg.NormalizePage(page, pageSize, 20, 200)
	return s.repo.AgentSess.ListByFilter(ctx, agent, state, priority, page, pageSize, uid, role)
}

// Confirm 网页端会话确认（与 IM 指令 ok/deny/done 同一状态机）。
// 非 admin 只能确认归属自己的会话；确认人记录为当前登录用户。
func (s *Service) Confirm(ctx context.Context, id uint, action, reason, uid, role string) (string, error) {
	if role != "admin" {
		sess, err := s.repo.AgentSess.FindById(ctx, id)
		if err != nil {
			return "", err
		}
		if sess == nil {
			return "", agentcmd.ErrSessionNotFound
		}
		if sess.Uid != uid {
			return "", pkg.NewForbidden("只能确认归属自己的会话")
		}
	}
	return agentcmd.ApplyConfirm(ctx, s.repo, id, action, reason, uid)
}

// Ack 会话确认结果查询（agent 侧回传，P2.4 后半）：agent hooks 脚本轮询本接口，
// 把 IM/网页侧的确认结果取回写回 agent 终端。scope 严格限制为 key 归属人（uid）。
// 会话存在但未确认时 ack 为 nil；会话不存在返回 404 语义错误。
func (s *Service) Ack(ctx context.Context, sessionId, uid string) (*AckResult, error) {
	if sessionId == "" {
		return nil, pkg.NewBadRequest("session_id is required")
	}
	sess, err := s.repo.AgentSess.FindBySessionIdAndUid(ctx, sessionId, uid)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		// 404 语义（BizError）：脚本侧据此区分"会话不存在"与"尚未确认"
		return nil, pkg.NewNotFound("agent session not found")
	}
	res := &AckResult{
		SessionId: sess.SessionId,
		Agent:     sess.Agent,
		State:     sess.State,
	}
	if sess.AckedAt != nil {
		res.Ack = &Ack{
			Action: sess.LastAckAction,
			By:     sess.AckedBy,
			Reason: sess.AckReason,
			At:     sess.AckedAt.UnixMilli(),
		}
	}
	return res, nil
}

// AckResult 回传查询结果：ack 为 nil 表示尚未确认（脚本继续轮询）
type AckResult struct {
	SessionId string `json:"sessionId"`
	Agent     string `json:"agent"`
	State     string `json:"state"`
	Ack       *Ack   `json:"ack"`
}

// Ack 确认动作：approve（放行/已提供输入）/ deny（拒绝）/ done（结束）
type Ack struct {
	Action string `json:"action"`
	By     string `json:"by"`
	Reason string `json:"reason,omitempty"`
	At     int64  `json:"at"` // UnixMilli
}
