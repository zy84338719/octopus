// 站内收件箱 API（P3.3）：入站通知的站内通知中心。
// inbox 行由入站接入（webhook/alert）自动写入，按接入通道归属人（uid）隔离。

include "base.thrift"

// ─── Inbox 数据结构 ──────────────────────────────────────────────────────────

struct InboxItem {
    1: optional i64 id (api.json="id")
    2: optional string source (api.json="source")
    3: optional string ref (api.json="ref")
    4: optional string title (api.json="title")
    5: optional string content (api.json="content")
    6: optional string priority (api.json="priority")
    7: optional string channelName (api.json="channelName")
    8: optional bool read (api.json="read")
    9: optional i64 createdAt (api.json="createdAt")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct InboxListReq {
    1: optional bool unreadOnly (api.query="unreadOnly")
    2: optional string source (api.query="source")
    3: optional string priority (api.query="priority")
    4: optional i32 page (api.query="page")
    5: optional i32 pageSize (api.query="pageSize")
}

struct InboxReadReq {
    // ids 与 all 二选一：all=true 标记全部未读
    1: optional list<i64> ids (api.body="ids")
    2: optional bool all (api.body="all")
}

struct InboxUnreadCountReq {
    1: optional base.Empty req (api.body="req")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct InboxListResp {
    1: optional list<InboxItem> list (api.json="list")
    2: optional i64 total (api.json="total")
    3: optional i64 unreadCount (api.json="unreadCount")
}

struct InboxReadResp {
    1: optional i64 marked (api.json="marked")
}

struct InboxUnreadCountResp {
    1: optional i64 count (api.json="count")
}
