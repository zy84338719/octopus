// 告警工单运维 API（P1 收尾）：firing/resolved 工单可视化 + 手动关单。
// 工单由入向告警接入链路自动创建/关单；resolve 用于误报等场景的手动终结。

include "base.thrift"

// ─── AlertTicket 数据结构 ────────────────────────────────────────────────────

struct AlertTicketItem {
    1: optional i64 id (api.json="id")
    2: optional string fingerprint (api.json="fingerprint")
    3: optional string source (api.json="source")
    4: optional string status (api.json="status")
    5: optional string severity (api.json="severity")
    6: optional string title (api.json="title")
    7: optional i32 suppressedCount (api.json="suppressedCount")
    8: optional i32 escalatedCount (api.json="escalatedCount")
    9: optional bool escalating (api.json="escalating")
    10: optional i64 firstSeenAt (api.json="firstSeenAt")
    11: optional i64 lastNotifiedAt (api.json="lastNotifiedAt")
    12: optional i64 resolvedAt (api.json="resolvedAt")
    13: optional string channelName (api.json="channelName")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct AlertTicketListReq {
    1: optional string status (api.query="status")   // firing / resolved；空 = 全部
    2: optional string source (api.query="source")   // prometheus / grafana / zeus
    3: optional i32 page (api.query="page")
    4: optional i32 pageSize (api.query="pageSize")
}

struct AlertTicketResolveReq {
    1: required i64 id (api.body="id")
    2: optional string reason (api.body="reason")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct AlertTicketListResp {
    1: optional list<AlertTicketItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct AlertTicketResolveResp {
    1: optional bool success (api.json="success")
}
