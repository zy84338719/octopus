// Prometheus/Grafana Webhook 接收 API

include "base.thrift"

struct WebhookAlert {
    1: optional string status (api.json="status")
    2: optional map<string,string> labels (api.json="labels")
    3: optional map<string,string> annotations (api.json="annotations")
    4: optional string startsAt (api.json="startsAt")
    5: optional string endsAt (api.json="endsAt")
    6: optional string generatorURL (api.json="generatorURL")
    7: optional string fingerprint (api.json="fingerprint")
    8: optional map<string,double> values (api.json="values")
    9: optional string silenceURL (api.json="silenceURL")
    10: optional string dashboardURL (api.json="dashboardURL")
    11: optional string imageURL (api.json="imageURL")
}

struct WebhookPayload {
    1: optional string version (api.json="version")
    2: optional string status (api.json="status")
    3: optional string receiver (api.json="receiver")
    4: optional list<WebhookAlert> alerts (api.json="alerts")
    5: optional map<string,string> groupLabels (api.json="groupLabels")
    6: optional map<string,string> commonLabels (api.json="commonLabels")
    7: optional map<string,string> commonAnnotations (api.json="commonAnnotations")
    8: optional string externalURL (api.json="externalURL")
    9: optional string groupKey (api.json="groupKey")
    10: optional string title (api.json="title")
    11: optional string message (api.json="message")
    12: optional string state (api.json="state")
    13: optional i32 orgId (api.json="orgId")
    14: optional string notificationReason (api.json="notification_reason")
    15: optional i64 truncatedAlerts (api.json="truncatedAlerts")
}

struct WebhookAlertChannelReq {
    1: optional string token (api.path="token")
    2: optional i64 templateId (api.query="template_id")
}

struct WebhookAlertChannelResp {
    1: optional bool success (api.json="success")
    2: optional string message (api.json="message")
    3: optional i32 sentCount (api.json="sentCount")
}
