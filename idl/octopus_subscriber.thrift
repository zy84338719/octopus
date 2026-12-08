// 订阅偏好 API（P3①）：按人管理通知通道偏好，路由规则 actions.subscribers 消费。

include "base.thrift"

// ─── Subscriber 数据结构 ─────────────────────────────────────────────────────

struct SubscriberItem {
    1: optional i64 id (api.json="id")
    2: optional string uid (api.json="uid")
    3: optional string displayName (api.json="displayName")
    4: optional list<i64> channels (api.json="channels")
    5: optional list<string> sources (api.json="sources")
    6: optional i32 quietStartMin (api.json="quietStartMin")
    7: optional i32 quietEndMin (api.json="quietEndMin")
    8: optional bool enabled (api.json="enabled")
    9: optional string quiet (api.json="quiet")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct SubscriberListReq {
    1: optional base.Empty req (api.body="req")
}

struct SubscriberCreateReq {
    1: required string uid (api.body="uid")
    2: optional string displayName (api.body="displayName")
    3: optional list<i64> channels (api.body="channels")
    4: optional list<string> sources (api.body="sources")
    5: optional i32 quietStartMin (api.body="quietStartMin")
    6: optional i32 quietEndMin (api.body="quietEndMin")
    7: optional bool enabled (api.body="enabled")
}

struct SubscriberUpdateReq {
    1: required i64 id (api.body="id")
    2: optional string displayName (api.body="displayName")
    3: optional list<i64> channels (api.body="channels")
    4: optional list<string> sources (api.body="sources")
    5: optional i32 quietStartMin (api.body="quietStartMin")
    6: optional i32 quietEndMin (api.body="quietEndMin")
    7: optional bool enabled (api.body="enabled")
}

struct SubscriberDeleteReq {
    1: required i64 id (api.body="id")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct SubscriberListResp {
    1: optional list<SubscriberItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct SubscriberActionResp {
    1: optional bool success (api.json="success")
}
