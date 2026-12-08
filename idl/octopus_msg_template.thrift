// 消息模板管理 API

include "base.thrift"

// ─── MsgTemplate 数据结构 ─────────────────────────────────────────────────────

struct VariableDef {
    1: optional string name (api.json="name")
    2: optional string type (api.json="type")
    3: optional bool required (api.json="required")
    4: optional string default (api.json="default")
    5: optional string description (api.json="description")
}

struct MsgTemplateItem {
    1: optional i64 id (api.json="id")
    2: optional string name (api.json="name")
    3: optional string templateContent (api.json="templateContent")
    4: optional string variables (api.json="variables")
    5: optional string category (api.json="category")
    6: optional string description (api.json="description")
    7: optional bool isDefault (api.json="isDefault")
    8: optional string creatorId (api.json="creatorId")
    9: optional string createdAt (api.json="createdAt")
    10: optional string updatedAt (api.json="updatedAt")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct MsgTemplateListReq {
    1: optional string category (api.query="category")
}

struct MsgTemplateCreateReq {
    1: required string name (api.body="name")
    2: required string templateContent (api.body="templateContent")
    3: optional string variables (api.body="variables")
    4: optional string category (api.body="category")
    5: optional string description (api.body="description")
}

struct MsgTemplateUpdateReq {
    1: required i64 id (api.body="id")
    2: optional string name (api.body="name")
    3: optional string templateContent (api.body="templateContent")
    4: optional string variables (api.body="variables")
    5: optional string category (api.body="category")
    6: optional string description (api.body="description")
}

struct MsgTemplateDeleteReq {
    1: required i64 id (api.body="id")
}

struct MsgTemplatePreviewReq {
    1: required i64 id (api.body="id")
    2: optional string content (api.body="content")
    3: optional string variables (api.body="variables")
    4: optional i64 channelId (api.body="channelId")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct MsgTemplateListResp {
    1: optional list<MsgTemplateItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct MsgTemplateCreateResp {
    1: optional MsgTemplateItem template (api.json="template")
}

struct MsgTemplateUpdateResp {
    1: optional bool success (api.json="success")
}

struct MsgTemplateDeleteResp {
    1: optional bool success (api.json="success")
}

struct MsgTemplatePreviewResp {
    1: optional string rendered (api.json="rendered")
}
