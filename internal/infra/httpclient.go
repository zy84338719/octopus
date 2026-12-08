package infra

// httpclient.go —— 出站 HTTP 客户端（进程级共享，连接池复用）。
//
// 组成：net/http 标准库 + oekit/tracing httpotel（出站链路透传）+ 本包
// OutboundDialFunc（两阶段 SSRF 拨号，防护器热替换即时生效）。
// 原 imroc/req 已收编下线：fluent 调用面收敛进 adapter/httpcore 的 httpDo，
// 传输纪律（SSRF/链路）单源在本文件。

import (
	"net/http"

	"github.com/oekit/tracing/httpotel"
)

// outboundHTTPClient 共享出站客户端。
//
// 无 Client.Timeout 整体超时——超时边界由调用方 ctx 收口（发送链路各环节
// 已带 deadline），与原 req.C().SetDial 行为对齐；Transport 从
// DefaultTransport 克隆以保留连接池/空闲连接等默认值，只替换 DialContext。
var outboundHTTPClient = &http.Client{
	Transport: httpotel.WrapTransport(outboundTransport()),
}

func outboundTransport() *http.Transport {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		// 标准库 DefaultTransport 恒为 *http.Transport；真到这分支说明运行时被换过
		return &http.Transport{DialContext: OutboundDialFunc}
	}
	clone := t.Clone()
	clone.DialContext = OutboundDialFunc
	return clone
}

// OutboundHTTPClient 出站 HTTP 客户端：DialContext 走 OutboundDialFunc
// （urlguard 两阶段防护），Transport 经 httpotel 注入 trace 传播头。
func OutboundHTTPClient() *http.Client { return outboundHTTPClient }
