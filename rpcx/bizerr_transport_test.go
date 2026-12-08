package rpcx_test

// kitex unary 业务错误传输语义钉住（2026-11-02 实测）：
// handler 返回 kerrors.BizStatusError 时，kitex unary service endpoint 是
// 「塞 rpcinfo 后 return nil」（server/server.go）——错误靠 TTHeader biz-status 头
// 带给对端。**不注册 transmeta.ServerTTHeaderHandler / ClientTTHeaderHandler
// （并用 TTHeader 协议）时，客户端拿到 (nil, nil) 假成功，业务错误静默丢失。**
// 本测试对照四种返回值的传输行为，防止 meta handler 回归缺失。

import (
	"context"
	stderrors "errors"
	"net"
	"testing"
	"time"

	"github.com/cloudwego/kitex/client"
	"github.com/cloudwego/kitex/pkg/kerrors"
	"github.com/cloudwego/kitex/pkg/transmeta"
	kitexserver "github.com/cloudwego/kitex/server"
	"github.com/cloudwego/kitex/transport"

	octopusrpc "github.com/zy84338719/octopus/kitex_gen/octopusrpc"
	octopusrpcservice "github.com/zy84338719/octopus/kitex_gen/octopusrpc/octopusrpcservice"
)

type probeHandler struct{ err error }

func (h *probeHandler) Ping(context.Context) (*octopusrpc.PingResp, error) {
	return nil, h.err
}
func (h *probeHandler) SendNotice(context.Context, *octopusrpc.SendNoticeReq) (*octopusrpc.SendNoticeResp, error) {
	return nil, h.err
}
func (h *probeHandler) QuickNotice(context.Context, *octopusrpc.QuickNoticeReq) (*octopusrpc.QuickNoticeResp, error) {
	return nil, h.err
}
func (h *probeHandler) TriggerTaskByToken(context.Context, *octopusrpc.TriggerTaskReq) (*octopusrpc.TriggerTaskResp, error) {
	return nil, h.err
}

func startProbeServer(t *testing.T, h octopusrpc.OctopusRPCService) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_, portStr, _ := net.SplitHostPort(addr)
	port := 0
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	_ = ln.Close()
	svr := octopusrpcservice.NewServer(h, kitexserver.WithServiceAddr(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: port}),
		kitexserver.WithMetaHandler(transmeta.ServerTTHeaderHandler))
	go func() { _ = svr.Run() }()
	t.Cleanup(func() { _ = svr.Stop() })
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return addr
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("probe server not ready")
	return ""
}

func TestBizErrorTransport(t *testing.T) {
	cases := map[string]error{
		"plain":   stderrors.New("plain boom"),
		"biz404":  kerrors.NewBizStatusError(404, "biz not found"),
		"nil":     nil,
		"wrapped": fmtWrap(),
	}
	for name, e := range cases {
		addr := startProbeServer(t, &probeHandler{err: e})
		cli, err := octopusrpcservice.NewClient("octopus",
			client.WithHostPorts(addr), client.WithRPCTimeout(2*time.Second),
			client.WithMetaHandler(transmeta.ClientTTHeaderHandler),
			client.WithTransportProtocol(transport.TTHeader))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		resp, err := cli.Ping(ctx)
		cancel()
		t.Logf("ERRPROBE %-8s resp=%v err=%#v", name, resp, err)
		if name == "biz404" {
			if _, ok := kerrors.FromBizStatusError(err); !ok {
				t.Fatalf("biz404 应类型化到达（meta handler 生效），got %#v", err)
			}
		}
		if name == "nil" && (err != nil || resp != nil) {
			// 空成功路径：handler 回 nil 错误时仍可能 (nil, nil)（Ping 返回 nil 结果）——只要 err 为 nil 即可
			if err != nil {
				t.Fatalf("nil 应无错，got %v", err)
			}
		}
	}
}

func fmtWrap() error {
	return stderrors.New("wrap src")
}
