// Agent 会话查询 API（P2 可观测性）：会话状态机/待确认提醒的可视化查询入口。

include "base.thrift"

// ─── AgentSession 数据结构 ───────────────────────────────────────────────────

struct AgentSessionItem {
    1: optional i64 id (api.json="id")
    2: optional string sessionId (api.json="sessionId")
    3: optional string agent (api.json="agent")
    4: optional string projectName (api.json="projectName")
    5: optional string branch (api.json="branch")
    6: optional string state (api.json="state")
    7: optional string priority (api.json="priority")
    8: optional string lastEvent (api.json="lastEvent")
    9: optional string lastMessage (api.json="lastMessage")
    10: optional bool reminderWorthy (api.json="reminderWorthy")
    11: optional string ackedBy (api.json="ackedBy")
    12: optional i32 escalatedCount (api.json="escalatedCount")
    13: optional i64 lastEventAt (api.json="lastEventAt")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct AgentSessionListReq {
    1: optional string agent (api.query="agent")
    2: optional string state (api.query="state")
    3: optional string priority (api.query="priority")
    4: optional i32 page (api.query="page")
    5: optional i32 pageSize (api.query="pageSize")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct AgentSessionListResp {
    1: optional list<AgentSessionItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}
struct AgentSessionConfirmReq {
    1: required i64 id (api.body="id")
    // ok = 确认（回到运行态）；deny = 拒绝（终结，可带原因）；done = 结束
    2: required string action (api.body="action")
    3: optional string reason (api.body="reason")
}

struct AgentSessionConfirmResp {
    1: optional bool success (api.json="success")
    2: optional string message (api.json="message")
}

// ─── agent 侧回传（P2.4 后半）───────────────────────────────────────────────
// ack 为 null 表示尚未确认（hooks 脚本继续轮询）

struct AgentSessionAck {
    1: optional string action (api.json="action") // approve / deny / done
    2: optional string by (api.json="by")
    3: optional string reason (api.json="reason")
    4: optional i64 at (api.json="at")
}

struct AgentSessionAckResp {
    1: optional string sessionId (api.json="sessionId")
    2: optional string agent (api.json="agent")
    3: optional string state (api.json="state")
    4: optional AgentSessionAck ack (api.json="ack")
}
