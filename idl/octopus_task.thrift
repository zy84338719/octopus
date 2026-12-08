
include "base.thrift"

// ─── TimerTask 数据结构 ──────────────────────────────────────────────────────

struct TimerTaskItem {
    1: optional i64 id (api.json="id")
    2: optional string name (api.json="name")
    3: optional string jobKey (api.json="jobKey")
    7: optional string specialData (api.json="specialData")
    8: optional string status (api.json="status")
    10: optional string holidayTactics (api.json="holidayTactics")
    11: optional i64 triggerTime (api.json="triggerTime")
    12: optional string username (api.json="username")
    13: optional i64 createdAt (api.json="createdAt")
    14: optional i64 updatedAt (api.json="updatedAt")
    15: optional i64 templateId (api.json="templateId")
    16: optional i64 channelId (api.json="channelId")
    17: optional string variables (api.json="variables")
    18: optional i64 digestWindowHours (api.json="digestWindowHours")
    19: optional string triggerToken (api.json="triggerToken")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct TaskCreateReq {
    1: required string name (api.body="name")
    5: optional string specialData (api.body="specialData")
    6: required string status (api.body="status")
    7: optional string cron (api.body="cron")
    8: required string holidayTactics (api.body="holidayTactics")
    9: optional string username (api.body="username")
    10: optional i64 templateId (api.body="templateId")
    11: optional i64 channelId (api.body="channelId")
    12: optional string variables (api.body="variables")
    13: optional i64 digestWindowHours (api.body="digestWindowHours")
}

struct TaskUpdateReq {
    1: required i64 id (api.body="id")
    2: optional string name (api.body="name")
    6: optional string specialData (api.body="specialData")
    7: optional string status (api.body="status")
    8: optional string cron (api.body="cron")
    9: optional string holidayTactics (api.body="holidayTactics")
    10: optional string username (api.body="username")
    11: optional i64 templateId (api.body="templateId")
    12: optional i64 channelId (api.body="channelId")
    13: optional string variables (api.body="variables")
    14: optional i64 digestWindowHours (api.body="digestWindowHours")
}

struct TaskDeleteReq {
    1: required i64 id (api.body="id")
}

struct TaskDetailReq {
    1: required i64 id (api.query="id")
}

struct TaskListReq {
    1: optional string name (api.query="name")
    2: optional string status (api.query="status")
    3: optional i64 startCreatedAt (api.query="startCreatedAt")
    4: optional i64 endCreatedAt (api.query="endCreatedAt")
    5: optional i32 page (api.query="page")
    6: optional i32 pageSize (api.query="pageSize")
    7: optional string keyword (api.query="keyword")
}

struct TaskBatchReq {
    1: required list<i64> ids (api.body="ids")
}

struct TaskTestReq {
    1: required i64 id (api.body="id")
}

struct TaskTriggerReq {
    1: required string token (api.path="token")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct TaskV2Resp {
    1: optional TimerTaskItem task (api.json="task")
}

struct TaskDeleteResp {
    1: optional bool success (api.json="success")
}

struct TaskListResp {
    1: optional list<TimerTaskItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct TaskBatchResp {
    1: optional list<TimerTaskItem> list (api.json="list")
}

struct TaskTestResp {
    1: optional bool executed (api.json="executed")
}

struct TaskTriggerResp {
    1: optional bool executed (api.json="executed")
    2: optional string message (api.json="message")
}


