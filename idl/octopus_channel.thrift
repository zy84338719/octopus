// 通道管理 API

include "base.thrift"

// ─── Channel 数据结构 ─────────────────────────────────────────────────────

struct ChannelItem {
    1: optional i64 id (api.json="id")
    2: optional string name (api.json="name")
    3: optional string type (api.json="type")
    4: optional string description (api.json="description")
    5: optional string config (api.json="config")
    6: optional i64 refId (api.json="refId")
    7: optional i32 status (api.json="status")
    8: optional bool isDefault (api.json="isDefault")
    9: optional string creatorId (api.json="creatorId")
    10: optional string createdAt (api.json="createdAt")
    11: optional string updatedAt (api.json="updatedAt")
}

struct ChannelTypeInfo {
    1: optional string type (api.json="type")
    2: optional string name (api.json="name")
    3: optional string description (api.json="description")
    4: optional string configSchema (api.json="configSchema")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct ChannelListReq {
    1: optional string type (api.query="type")
    2: optional i32 page (api.query="page")
    3: optional i32 pageSize (api.query="pageSize")
}

struct ChannelCreateReq {
    1: required string name (api.body="name")
    2: required string type (api.body="type")
    3: optional string description (api.body="description")
    4: required string config (api.body="config")
    5: optional i64 refId (api.body="refId")
    6: optional i32 status (api.body="status")
}

struct ChannelUpdateReq {
    1: required i64 id (api.body="id")
    2: optional string name (api.body="name")
    3: optional string description (api.body="description")
    4: optional string config (api.body="config")
    5: optional i32 status (api.body="status")
}

struct ChannelDeleteReq {
    1: required i64 id (api.body="id")
}

struct ChannelDetailReq {
    1: required i64 id (api.query="id")
}

struct ChannelTestReq {
    1: required i64 id (api.body="id")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct ChannelListResp {
    1: optional list<ChannelItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct ChannelCreateResp {
    1: optional ChannelItem channel (api.json="channel")
}

struct ChannelUpdateResp {
    1: optional bool success (api.json="success")
}

struct ChannelDeleteResp {
    1: optional bool success (api.json="success")
}

struct ChannelDetailResp {
    1: optional ChannelItem channel (api.json="channel")
}

struct ChannelTestResp {
    1: optional bool success (api.json="success")
    2: optional string message (api.json="message")
}

struct ChannelTypesResp {
    1: optional list<ChannelTypeInfo> types (api.json="types")
}

// ─── 微信 ClawBot 扫码绑定 ────────────────────────────────────────────────

struct WeixinClawQRCodeReq {
    1: required i64 id (api.path="id")
}

struct WeixinClawQRCodeResp {
    1: required string qrcode (api.json="qrcode")
    2: required string url (api.json="url")
}

struct WeixinClawQRCodePNGReq {
    1: required i64 id (api.path="id")
    2: optional string url (api.query="url")
}

struct WeixinClawQRCodePNGResp {
    1: required binary image (api.body="image")
}

struct WeixinClawBindStatusReq {
    1: required i64 id (api.path="id")
    2: required string qrcode (api.query="qrcode")
}

struct WeixinClawBindStatusResp {
    1: required string status (api.json="status")
}
