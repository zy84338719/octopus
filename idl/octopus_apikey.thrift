// 集成方 API Key（P3⑥ octopus 侧先行）：管理外部系统调用凭证。
// 管理面 /api/v2/apikey/* 走 zeus JWT（同其他管理接口）；
// 使用面 /api/v2/ext/* 由 X-API-Key 凭证鉴权（octopus KeyAuth 中间件），
// 需 zeus 网关为该前缀配 skip_auth 后激活。

include "base.thrift"

// ─── ApiKey 数据结构 ─────────────────────────────────────────────────────────

struct ApiKeyItem {
    1: optional i64 id (api.json="id")
    2: optional string name (api.json="name")
    3: optional string keyPrefix (api.json="keyPrefix")
    4: optional i32 rateLimitPerMin (api.json="rateLimitPerMin")
    5: optional bool enabled (api.json="enabled")
    6: optional string lastUsedAt (api.json="lastUsedAt")
    7: optional string createdAt (api.json="createdAt")
}

// ─── 管理面请求 ──────────────────────────────────────────────────────────────

struct ApiKeyListReq {
    1: optional base.Empty req (api.body="req")
}

struct ApiKeyCreateReq {
    1: required string name (api.body="name")
    2: optional i32 rateLimitPerMin (api.body="rateLimitPerMin")
}

// CreateResp.key 为明文密钥，仅创建响应返回一次（库内只存哈希）
struct ApiKeyCreateResp {
    1: optional bool success (api.json="success")
    2: optional string key (api.json="key")
    3: optional ApiKeyItem item (api.json="item")
}

struct ApiKeyUpdateReq {
    1: required i64 id (api.body="id")
    2: optional string name (api.body="name")
    3: optional i32 rateLimitPerMin (api.body="rateLimitPerMin")
    4: optional bool enabled (api.body="enabled")
}

struct ApiKeyDeleteReq {
    1: required i64 id (api.body="id")
}

struct ApiKeyListResp {
    1: optional list<ApiKeyItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct ApiKeyActionResp {
    1: optional bool success (api.json="success")
}

// ─── 使用面（/api/v2/ext/*，X-API-Key 凭证）──────────────────────────────────

struct ExtQuickSendReq {
    1: required i64 channelId (api.body="channelId")
    2: required string content (api.body="content")
    3: optional string msgType (api.body="msgType")
}

// agent 侧回传：hooks 脚本轮询会话确认结果（scope = key 归属人）
struct ExtAgentAckReq {
    1: required string sessionId (api.query="session_id")
}
