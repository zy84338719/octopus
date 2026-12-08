// Package rpcx octopus 对内 RPC 的客户端侧适配（Kitex，契约 idl/octopus_rpc.thrift）。
//
// 服务间通信约束：S2S 一律走本契约；浏览器/集成方/webhook 入口走 hz HTTP（/api/v2/*）。
// 消费方（其他服务）引本模块取客户端构造器，依赖方向保持 消费方 ← octopus（kitex_gen
// 归属 octopus 模块，放消费方会构成 module 环）。
//
// 服务发现：服务间调用经 oekit NNS 解析（NewClient，注册/发现同名 ServiceName）；
// 直连仅限测试回环、rpcsmoke 与本地 port-forward 调试（NewClientAddr）。
package rpcx

import (
	"errors"
	"time"

	ekitkitex "github.com/oekit/kitex"
	nnskitex "github.com/oekit/kitex/nns/kitex"
	kitexotel "github.com/oekit/kitex/observability/tracing/instrumentation/kitexotel"
	nnsclient "github.com/oekit/nns/client"

	"github.com/cloudwego/kitex/client"

	octopusrpcservice "github.com/zy84338719/octopus/kitex_gen/octopusrpc/octopusrpcservice"
)

// ServiceName 是 octopus RPC 端点在 NNS 的注册/发现服务名（main.go 以 RegisterAs
// 注册 RPC 端口，客户端以同名解析）。与 HTTP 短名 "octopus" 分名注册——NNS 的
// Instance 是单端口模型，一个进程双端点各占一个名字，避免 HTTP/RPC 实例混出。
const ServiceName = "octopus-rpc"

// NewClient 经 NNS 服务发现构造 octopus RPC 客户端（服务间调用标准路径）。
// svcClient 为调用方进程的 NNS 客户端（nns.NNSClient.ServiceClient()），按
// ServiceName 解析实例；静态实例/mock/注册中心多级降级由 NNS 承担。
//
// 业务错误通路由 ekitkitex.WithBizErrorBridge 一站解决（oekit/kitex#94 修复后）：
//   - 自动附加 TTHeaderFramed + ClientTTHeaderHandler——缺任一环节业务错误被
//     静默吞成 (nil, nil) 假成功（传输语义由 bizerr_transport_test.go 钉住）；
//   - 链内收敛类型化 BizStatusError（middleware 出口读 rpcinfo.BizStatusErr，
//     覆盖 err==nil 分支）→ pkg BizError 沿 error 通道上抛。
//
// 服务端对称用 ekitkitex.WithBizErrorBridgeServer（main.go）。
func NewClient(svcClient *nnsclient.ServiceClient) (octopusrpcservice.Client, error) {
	if svcClient == nil {
		return nil, errors.New("rpcx: nns service client is nil")
	}
	return newClient(client.WithResolver(nnskitex.NewResolver(svcClient)))
}

// NewClientAddr 直连指定地址构造客户端（测试回环、rpcsmoke、本地 port-forward 调试），
// 不经服务发现。服务间调用请用 NewClient。
func NewClientAddr(addr string) (octopusrpcservice.Client, error) {
	return newClient(client.WithHostPorts(addr))
}

func newClient(dial client.Option) (octopusrpcservice.Client, error) {
	opts := []client.Option{
		dial,
		client.WithRPCTimeout(3 * time.Second),
		client.WithConnectTimeout(time.Second),
		ekitkitex.WithBizErrorBridge(),
	}
	// OTel 链路透传（oekit kitexotel）：metainfo handler + SpanContext 注入，
	// 与 ClientTTHeaderHandler 是 append 语义共存（kitex MetaHandlers 聚合）。
	// 调用方进程未 tracing.Init 时 span ctx 无效、零开销跳过。
	opts = append(opts, kitexotel.NewTracingClientOptions()...)
	return octopusrpcservice.NewClient(ServiceName, opts...)
}
