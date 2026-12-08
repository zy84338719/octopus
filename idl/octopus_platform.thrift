
include "base.thrift"

// ─── Platform 数据结构 ────────────────────────────────────────────────────────

struct PlatformItem {
    1: optional i64 id (api.json="id")
    2: optional string name (api.json="name")
    3: optional i64 type (api.json="type")
    4: optional string desc (api.json="desc")
    5: optional string demo_info (api.json="demoInfo")
    6: optional string icon (api.json="icon")
    7: optional string config_schema (api.json="configSchema")
    8: optional string payload_templates (api.json="payloadTemplates")
    9: optional string default_headers (api.json="defaultHeaders")
    10: optional string http_method (api.json="httpMethod")
    11: optional string signature_method (api.json="signatureMethod")
    12: optional bool is_system (api.json="isSystem")
    13: optional i64 creator_id (api.json="creatorId")
    14: optional i64 created_at (api.json="createdAt")
    15: optional i64 updated_at (api.json="updatedAt")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct PlatformCreateReq {
    1: required string name (api.body="name")
    2: optional string desc (api.body="desc")
    3: optional string icon (api.body="icon")
    4: required string payload_templates (api.body="payload_templates")
    5: optional string default_headers (api.body="default_headers")
    6: optional string http_method (api.body="http_method")
    7: optional string signature_method (api.body="signature_method")
    8: optional string config_schema (api.body="config_schema")
    9: optional string demo_info (api.body="demo_info")
    10: optional i64 creator_id (api.body="creator_id")
}

struct PlatformUpdateReq {
    1: required i64 type (api.body="type")
    2: optional string name (api.body="name")
    3: optional string desc (api.body="desc")
    4: optional string icon (api.body="icon")
    5: optional string payload_templates (api.body="payload_templates")
    6: optional string default_headers (api.body="default_headers")
    7: optional string http_method (api.body="http_method")
    8: optional string signature_method (api.body="signature_method")
    9: optional string config_schema (api.body="config_schema")
    10: optional string demo_info (api.body="demo_info")
}

struct PlatformDeleteReq {
    1: required i64 type (api.body="type")
}

struct PlatformListReq {
    1: optional i64 creator_id (api.query="creator_id")
    2: optional bool system_only (api.query="system_only")
}

struct PlatformDetailReq {
    1: required i64 type (api.query="type")
}

struct PlatformPreviewReq {
    1: optional i64 platform_type (api.body="platform_type")
    2: optional string payload_template (api.body="payload_template")
    3: required string content (api.body="content")
    4: required string msg_type (api.body="msg_type")
    5: optional string extra (api.body="extra")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct PlatformCreateResp {
    1: optional PlatformItem data (api.json="data")
}

struct PlatformUpdateResp {
    1: optional PlatformItem data (api.json="data")
}

struct PlatformDeleteResp {
    1: optional bool success (api.json="success")
}

struct PlatformListResp {
    1: optional list<PlatformItem> list (api.json="list")
    2: optional i64 total (api.json="total")
}

struct PlatformDetailResp {
    1: optional PlatformItem data (api.json="data")
}

struct PlatformPreviewResp {
    1: optional string rendered_payload (api.json="renderedPayload")
}


