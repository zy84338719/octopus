// 发送日志查询 API

include "base.thrift"

// ─── SendLog 数据结构 ─────────────────────────────────────────────────────────

struct SendLogItem {
    1: optional i64 id (api.json="id")
    2: optional i64 taskId (api.json="taskId")
    3: optional string status (api.json="status")
    4: optional i32 statusCode (api.json="statusCode")
    5: optional string errorMsg (api.json="errorMsg")
    6: optional i32 platformType (api.json="platformType")
    7: optional string msgType (api.json="msgType")
    8: optional string webhookUrl (api.json="webhookUrl")
    9: optional string requestBody (api.json="requestBody")
    10: optional string responseBody (api.json="responseBody")
    11: optional string payload (api.json="payload")
    12: optional i64 duration (api.json="duration")
    13: optional i32 retryCount (api.json="retryCount")
    14: optional i64 channelId (api.json="channelId")
    15: optional string channelName (api.json="channelName")
    16: optional i64 templateId (api.json="templateId")
    17: optional string createdAt (api.json="createdAt")
}

struct SendLogListReq {
    1: optional i64 taskId (api.query="taskId")
    2: optional string status (api.query="status")
    3: optional string platformType (api.query="platformType")
    4: optional string startTime (api.query="startTime")
    5: optional string endTime (api.query="endTime")
    6: optional i32 page (api.query="page")
    7: optional i32 pageSize (api.query="pageSize")
}

struct SendLogDetailReq {
    1: required i64 id (api.body="id")
}

struct SendLogStatsReq {
    1: optional string startTime (api.query="startTime")
    2: optional string endTime (api.query="endTime")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct SendLogListResp {
    1: optional list<SendLogItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct SendLogDetailResp {
    1: optional SendLogItem detail (api.json="detail")
}

struct SendLogStatsItem {
    1: optional string status (api.json="status")
    2: optional i64 count (api.json="count")
}

struct SendLogStatsResp {
    1: optional list<SendLogStatsItem> stats (api.json="stats")
    2: optional i64 total (api.json="total")
}


