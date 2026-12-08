// 统一发送 API

include "base.thrift"

struct SendChannelResult {
    1: optional i64 channelId (api.json="channelId")
    2: optional string channelName (api.json="channelName")
    3: optional string status (api.json="status")
    4: optional string error (api.json="error")
    5: optional i64 duration (api.json="duration")
    6: optional i32 statusCode (api.json="statusCode")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct SendReq {
    1: optional i64 templateId (api.body="templateId")
    2: required list<i64> channelIds (api.body="channelIds")
    3: optional map<string,string> variables (api.body="variables")
    4: optional string msgType (api.body="msgType")
}

struct SendQuickReq {
    1: required i64 channelId (api.body="channelId")
    2: required string content (api.body="content")
    3: optional string msgType (api.body="msgType")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct SendResp {
    1: optional list<SendChannelResult> results (api.json="results")
    2: optional i32 total (api.json="total")
    3: optional i32 success (api.json="success")
    4: optional i32 failed (api.json="failed")
}

struct SendQuickResp {
    1: optional string status (api.json="status")
    2: optional string error (api.json="error")
    3: optional i64 duration (api.json="duration")
    4: optional i32 statusCode (api.json="statusCode")
}
