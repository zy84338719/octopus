include "base.thrift"

// ─── 内容源数据结构 ────────────────────────────────────────────────────────────

struct ConfigFieldItem {
    1: optional string key (api.json="key")
    2: optional string label (api.json="label")
    3: optional string fieldType (api.json="field_type")
    4: optional list<string> options (api.json="options")
    5: optional string defaultValue (api.json="default_value")
}

struct ContentSourceItem {
    1: optional string type (api.json="type")
    2: optional string name (api.json="name")
    3: optional string description (api.json="description")
    4: optional string category (api.json="category")
    5: optional string sampleOutput (api.json="sample_output")
    6: optional string templateSnippet (api.json="template_snippet")
    7: optional list<ConfigFieldItem> configFields (api.json="config_fields")
}

// ─── 请求结构 ────────────────────────────────────────────────────────────────

struct ContentSourcesReq {}

struct ContentPreviewReq {
    1: optional string type (api.body="type")
    2: optional string config (api.body="config")
}

// ─── 响应结构 ────────────────────────────────────────────────────────────────

struct ContentSourcesResp {
    1: optional list<ContentSourceItem> list (api.json="list")
}

struct ContentPreviewResp {
    1: optional string type (api.json="type")
    2: optional string data (api.json="data")
}


