// octopus_rpc.thrift — octopus 对内 RPC 契约（Kitex/Thrift）
//
// 服务间通信约束：S2S 一律走本契约（Kitex）；浏览器/集成方/webhook 入口走 hz HTTP
// （/api/v2/*）。本契约只收对内语义稳定的方法，外部形态（URL token、X-API-Key）不进 RPC。
//
// 生成：kitex -module github.com/zy84338719/octopus idl/octopus_rpc.thrift
// 端口：k8s HTTP 8080 / RPC 9090；本地调试 HTTP 19015 / RPC 19016
// 发现：oekit NNS，服务名 octopus-rpc（rpcx.NewClient，与 HTTP 短名 octopus 分名注册）
//
// 身份语义：调用方为集群内受信服务（网络边界 + 端口不对外）；uid 为「以谁的身份」
// 的作用域声明——非空按该用户可见范围校验目标通道，空 = 系统全量（admin 视角）。

namespace go octopusrpc

// ==================== 基础 ====================

struct PingResp {
    1: bool ok
}

// ==================== 统一发送 ====================

struct SendNoticeReq {
    1: i64 templateId
    2: list<i64> channelIds
    3: optional map<string, string> variables
    4: optional string msgType
    5: optional string uid
    6: optional string idempotencyKey
}

struct ChannelResult {
    1: i64 channelId
    2: string channelName
    3: string status          // success | failed
    4: optional string error
    5: i64 durationMs
    6: i32 statusCode
    7: i32 retryCount
}

struct SendNoticeResp {
    1: list<ChannelResult> results
    2: i32 total
    3: i32 success
    4: i32 failed
    5: bool duplicated        // 幂等键命中：部分/全部通道回放上次结果
}

struct QuickNoticeReq {
    1: i64 channelId
    2: string content
    3: optional string msgType
    4: optional string uid
    5: optional string idempotencyKey
}

struct QuickNoticeResp {
    1: string status          // success | failed
    2: optional string error
    3: i32 statusCode
    4: i64 durationMs
}

// ==================== 定时任务触发 ====================

struct TriggerTaskReq {
    1: string triggerToken    // 任务触发凭证（task_timer.trigger_token），凭证即身份
}

struct TriggerTaskResp {
    1: bool executed
    2: optional string message
}

// ==================== 服务 ====================

service OctopusRPCService {
    PingResp Ping()
    SendNoticeResp SendNotice(1: SendNoticeReq req)
    QuickNoticeResp QuickNotice(1: QuickNoticeReq req)
    TriggerTaskResp TriggerTaskByToken(1: TriggerTaskReq req)
}
