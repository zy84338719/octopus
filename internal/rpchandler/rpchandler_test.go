package rpchandler_test

import (
	"context"
	stderrors "errors"
	"testing"

	"github.com/cloudwego/kitex/pkg/kerrors"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/rpchandler"
	"github.com/zy84338719/octopus/internal/testdb"
	octopusrpc "github.com/zy84338719/octopus/kitex_gen/octopusrpc"
	"github.com/zy84338719/octopus/pkg"
)

// rpcFakeAdapter 可编程假适配器（注册为通道类型 rpc_fake）
type rpcFakeAdapter struct {
	adapter.ChannelAdapter
}

func (f *rpcFakeAdapter) Type() string                                { return "rpc_fake" }
func (f *rpcFakeAdapter) ValidateConfig(map[string]interface{}) error { return nil }
func (f *rpcFakeAdapter) Send(ctx context.Context, ch adapter.ChannelView, content, msgType string) (*adapter.ChannelSendResult, error) {
	return &adapter.ChannelSendResult{StatusCode: 200}, nil
}

func setupRPCFixture(t *testing.T) {
	t.Helper()
	_, _ = testdb.Setup(t)
	t.Cleanup(func() { repository.Default = nil })
	engine.DefaultDispatcher = engine.NewChannelDispatcher(repository.Default)
	t.Cleanup(func() { engine.DefaultDispatcher = nil })

	adapter.RegisterChannelAdapter("rpc_fake", &rpcFakeAdapter{})
	engine.ResetChannelLimiters()
	t.Cleanup(engine.ResetChannelLimiters)
}

func TestPing(t *testing.T) {
	resp, err := rpchandler.New().Ping(context.Background())
	if err != nil || !resp.Ok {
		t.Fatalf("Ping 应 ok，got %v %v", resp, err)
	}
}

func TestToRPCErrorMapping(t *testing.T) {
	// 经 SendNotice 的错误路径验证 BizError → BizStatusError（方法层映射）。
	setupRPCFixture(t)
	svc := rpchandler.New()
	ctx := context.Background()

	// 不存在的模板 → pkg NotFound(404) → kerrors.BizStatusError
	_, err := svc.SendNotice(ctx, &octopusrpc.SendNoticeReq{TemplateId: 999999, ChannelIds: []int64{1}})
	if err == nil {
		t.Fatal("不存在的模板应报错")
	}
	var biz *pkg.AppError
	if stderrors.As(err, &biz) {
		t.Fatalf("RPC 出站错误应已是 kitex BizStatusError 而非 pkg.BizError，got %T", err)
	}
	if _, ok := kerrors.FromBizStatusError(err); !ok {
		// 服务端 handler 返回的单元语义应是 BizStatusError（FromBizStatusError 可提取）；
		// 客户端侧经 unary thrift 传输后可能降级为 DetailedError 文本（见 oekit/kitex bridge 注释）
		t.Fatalf("应为 BizStatusError，got %T: %v", err, err)
	}
}

func TestSendNoticeAndQuickNotice(t *testing.T) {
	setupRPCFixture(t)
	ctx := context.Background()

	ch := &models.Channel{Name: "rpc-target", Type: "rpc_fake", Config: "{}", Status: 1}
	ch.ID = 77001
	if err := repository.Default.Channel.Create(ctx, ch); err != nil {
		t.Fatal(err)
	}
	tmpl := &models.MsgTemplate{Name: "rpc-tpl", TemplateContent: "[rpc] {{.content}}", Variables: `[{"name":"content"}]`, Category: "test"}
	if err := repository.Default.MsgTemplate.Create(ctx, tmpl); err != nil {
		t.Fatal(err)
	}

	svc := rpchandler.New()
	resp, err := svc.SendNotice(ctx, &octopusrpc.SendNoticeReq{
		TemplateId: int64(tmpl.ID),
		ChannelIds: []int64{int64(ch.ID)},
		Variables:  map[string]string{"content": "hello"},
	})
	if err != nil {
		t.Fatalf("SendNotice: %v", err)
	}
	if resp.Success != 1 || len(resp.Results) != 1 {
		t.Fatalf("期望 1 成功，got %+v", resp)
	}
	if resp.Results[0].ChannelName != "rpc-target" {
		t.Fatalf("结果应回带通道名，got %q", resp.Results[0].ChannelName)
	}

	q, err := svc.QuickNotice(ctx, &octopusrpc.QuickNoticeReq{ChannelId: int64(ch.ID), Content: "quick"})
	if err != nil {
		t.Fatalf("QuickNotice: %v", err)
	}
	if q.Status != "success" {
		t.Fatalf("QuickNotice 应 success，got %q", q.Status)
	}
}
