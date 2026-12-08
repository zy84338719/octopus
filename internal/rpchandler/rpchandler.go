// Package rpchandler 对内 RPC 服务实现（Kitex，契约 idl/octopus_rpc.thrift）。
//
// 服务间通信约束：S2S 一律走本契约；浏览器/集成方/webhook 入口走 hz HTTP（/api/v2/*）。
// 本层只做契约 ↔ service 的映射，业务语义（幂等/重试/限流/熔断）全部由 engine 承载，
// 与 hz handler 走同一 service——两条入口的行为不漂移。
//
// 身份语义：调用方为集群内受信服务；uid 非空按该用户可见范围校验目标通道，
// 空 = 系统全量（admin 视角）。业务错误映射为 kerrors.BizStatusError 上抛。
package rpchandler

import (
	"context"
	"errors"

	"github.com/cloudwego/kitex/pkg/kerrors"

	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/service/send"
	tasksvc "github.com/zy84338719/octopus/internal/service/task"
	octopusrpc "github.com/zy84338719/octopus/kitex_gen/octopusrpc"
	"github.com/zy84338719/octopus/pkg"
)

// Service OctopusRPCService 的实现。
type Service struct{}

// New 构造 RPC 服务实现（无状态：每次调用走 service 层入口）。
func New() *Service { return &Service{} }

// BizErrorMapper server 侧通用错误映射（kitex#122 WithBizErrorMapper 收编）：
// pkg AppError → 类型化 BizStatusError 在中间件出口对**所有** outbound error
// 单点生效——逐 return 点的 toRPCError 人工纪律退役（octopus 4 方法漏 1 实证）。
// 已是 BizStatusError 的错误由库原样透传，mapper 不覆盖显式桥。
func BizErrorMapper(err error) (int32, string, bool) {
	var biz *pkg.AppError
	if errors.As(err, &biz) {
		return int32(biz.BizCode), biz.Message, true
	}
	return 0, "", false
}

// toRPCError 兼容面：显式映射仍可用（与 BizErrorMapper 同一条判定）。
func toRPCError(err error) error {
	if err == nil {
		return nil
	}
	if code, msg, ok := BizErrorMapper(err); ok {
		return kerrors.NewBizStatusError(code, msg)
	}
	return err
}

// scopeFor 计算作用域：uid 空 = 系统全量（admin）；非空 = 该用户视角。
func scopeFor(uid string) (string, string) {
	if uid == "" {
		return "", "admin"
	}
	return uid, ""
}

// Ping 探活（消费方 /health 的 rpc 检查用）。
func (s *Service) Ping(ctx context.Context) (*octopusrpc.PingResp, error) {
	return &octopusrpc.PingResp{Ok: true}, nil
}

// SendNotice 模板发送到多通道（同步返回逐通道结果）。
func (s *Service) SendNotice(ctx context.Context, req *octopusrpc.SendNoticeReq) (*octopusrpc.SendNoticeResp, error) {
	uid, role := scopeFor(req.GetUid())
	resp, err := send.NewSendService().Send(ctx, &engine.SendRequest{
		TemplateId:     uint(req.GetTemplateId()),
		ChannelIds:     toUintIDs(req.GetChannelIds()),
		Variables:      req.GetVariables(),
		MsgType:        req.GetMsgType(),
		IdempotencyKey: req.GetIdempotencyKey(),
		Uid:            uid,
		Role:           role,
	})
	if err != nil {
		return nil, toRPCError(err)
	}
	out := &octopusrpc.SendNoticeResp{
		Total:      int32(resp.Total),
		Success:    int32(resp.Success),
		Failed:     int32(resp.Failed),
		Duplicated: resp.Duplicated,
		Results:    make([]*octopusrpc.ChannelResult_, 0, len(resp.Results)),
	}
	for _, r := range resp.Results {
		out.Results = append(out.Results, &octopusrpc.ChannelResult_{
			ChannelId:   int64(r.ChannelId),
			ChannelName: r.ChannelName,
			Status:      r.Status,
			Error:       strPtrOrNil(r.Error),
			DurationMs:  r.Duration,
			StatusCode:  int32(r.StatusCode),
			RetryCount:  int32(r.RetryCount),
		})
	}
	return out, nil
}

// QuickNotice 免模板快速发送到单通道。
func (s *Service) QuickNotice(ctx context.Context, req *octopusrpc.QuickNoticeReq) (*octopusrpc.QuickNoticeResp, error) {
	uid, role := scopeFor(req.GetUid())
	result, err := send.NewSendService().SendQuick(ctx, uint(req.GetChannelId()), req.GetContent(), req.GetMsgType(), uid, role)
	if err != nil {
		return nil, toRPCError(err)
	}
	return &octopusrpc.QuickNoticeResp{
		Status:     result.Status,
		Error:      strPtrOrNil(result.Error),
		StatusCode: int32(result.StatusCode),
		DurationMs: result.Duration,
	}, nil
}

// TriggerTaskByToken 按触发凭证执行一次任务（与 hz 的 /api/v2/task/trigger/{token} 同语义；
// 该 HTTP 端点保留给 zeus task 的 HTTP 执行器回调，服务间新集成走 RPC）。
func (s *Service) TriggerTaskByToken(ctx context.Context, req *octopusrpc.TriggerTaskReq) (*octopusrpc.TriggerTaskResp, error) {
	task, err := tasksvc.NewTaskService().TriggerByToken(ctx, req.GetTriggerToken())
	if err != nil {
		return nil, toRPCError(err)
	}
	executed, err := tasksvc.Execute(ctx, task)
	if err != nil {
		// 业务错误同样经 toRPCError 映射为 BizStatusError——漏映射会以未类型化
		// 传输错误上抛，消费方同客户端 SendNotice 收类型化错误、本方法收 generic
		// error，同服务内行为漂移（toRPCError 逐点人工纪律的漏点实证）
		return nil, toRPCError(err)
	}
	if !executed {
		return &octopusrpc.TriggerTaskResp{Executed: false, Message: strPtrOrNil("skipped by holiday policy")}, nil
	}
	return &octopusrpc.TriggerTaskResp{Executed: true, Message: strPtrOrNil("ok")}, nil
}

func toUintIDs(ids []int64) []uint {
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		out = append(out, uint(id))
	}
	return out
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
