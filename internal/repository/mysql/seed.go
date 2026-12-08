package mysql

import (
	"encoding/json"

	"github.com/zy84338719/octopus/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SeedBotTypes(db *gorm.DB) error {
	botTypes := []models.BotType{
		{
			Type:             1,
			Name:             "微信机器人",
			Desc:             "通过 wechat-bot 服务发送消息",
			DemoInfo:         `{"webhook_url":"http://wechat-bot/send"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"sign_secret","label":"签名密钥","type":"string","required":false}]}`,
			PayloadTemplates: `{"text":"{\"content\": \"{{.content | json}}\"}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "none",
			IsSystem:         true,
		},
		{
			Type:             2,
			Name:             "企业微信机器人",
			Desc:             "企业微信群机器人 Webhook",
			DemoInfo:         `{"webhook_url":"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx","msg_type":"markdown"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"msg_type","label":"消息类型","type":"select","options":["text","markdown","image","news"],"default":"text"}]}`,
			PayloadTemplates: `{"text":"{\"msgtype\":\"text\",\"text\":{\"content\":\"{{.content | json}}\"}}","markdown":"{\"msgtype\":\"markdown\",\"markdown\":{\"content\":\"{{.content | json}}\"}}","image":"{\"msgtype\":\"image\",\"image\":{\"base64\":\"{{.image_base64 | json}}\",\"md5\":\"{{.image_md5 | json}}\"}}","news":"{\"msgtype\":\"news\",\"news\":{\"articles\":[{\"title\":\"{{.title | json}}\",\"description\":\"{{.content | json}}\",\"url\":\"{{.url | json}}\",\"picurl\":\"{{.picurl | json}}\"}]}}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "none",
			IsSystem:         true,
		},
		{
			Type:             3,
			Name:             "飞书机器人",
			Desc:             "飞书群机器人 Webhook",
			DemoInfo:         `{"webhook_url":"https://open.feishu.cn/open-apis/bot/v2/hook/xxx","msg_type":"text"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"sign_secret","label":"签名密钥","type":"string","required":false},{"key":"msg_type","label":"消息类型","type":"select","options":["text","interactive","post"],"default":"text"}]}`,
			PayloadTemplates: `{"text":"{\"msg_type\":\"text\",\"content\":{\"text\":\"{{.content | json}}\"}}","interactive":"{\"msg_type\":\"interactive\",\"card\":{\"elements\":[{\"tag\":\"markdown\",\"content\":\"{{.content | json}}\"}],\"header\":{\"title\":{\"tag\":\"plain_text\",\"content\":\"{{.title | json}}\"}}}}","post":"{\"msg_type\":\"post\",\"content\":{\"post\":{\"zh_cn\":{\"title\":\"{{.title | json}}\",\"content\":[[{\"tag\":\"text\",\"text\":\"{{.content | json}}\"}]]}}}}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "feishu_sign_body",
			IsSystem:         true,
		},
		{
			Type:             4,
			Name:             "蓝信机器人",
			Desc:             "蓝信群机器人 Webhook",
			DemoInfo:         `{"webhook_url":"https://lanxin.example.com/webhook/xxx","msg_type":"text"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"sign_secret","label":"加签密钥","type":"string","required":false},{"key":"msg_type","label":"消息类型","type":"select","options":["text","appCard","linkCard"],"default":"text"}]}`,
			PayloadTemplates: `{"text":"{\"msgType\":\"text\",\"msgData\":{\"text\":{\"content\":\"{{.content | json}}\"}}}","appCard":"{\"msgType\":\"appCard\",\"msgData\":{\"appCard\":{\"headTitle\":\"{{.title | json}}\",\"bodyTitle\":\"{{.title | json}}\",\"bodyContent\":\"{{.content | json}}\"}}}","linkCard":"{\"msgType\":\"linkCard\",\"msgData\":{\"linkCard\":{\"title\":\"{{.title | json}}\",\"description\":\"{{.content | json}}\",\"link\":\"\"}}}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "lanxin_sign_body",
			IsSystem:         true,
		},
		{
			Type:             5,
			Name:             "钉钉机器人",
			Desc:             "钉钉群机器人 Webhook",
			DemoInfo:         `{"webhook_url":"https://oapi.dingtalk.com/robot/send?access_token=xxx","msg_type":"markdown"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"sign_secret","label":"签名密钥","type":"string","required":false},{"key":"keywords","label":"关键词列表","type":"array","required":false},{"key":"msg_type","label":"消息类型","type":"select","options":["text","markdown","actionCard"],"default":"text"}]}`,
			PayloadTemplates: `{"text":"{\"msgtype\":\"text\",\"text\":{\"content\":\"{{.content | json}}\"}}","markdown":"{\"msgtype\":\"markdown\",\"markdown\":{\"title\":\"{{.title | json}}\",\"text\":\"{{.content | json}}\"}}","actionCard":"{\"msgtype\":\"actionCard\",\"actionCard\":{\"title\":\"{{.title | json}}\",\"text\":\"{{.content | json}}\",\"singleTitle\":\"查看详情\",\"singleURL\":\"{{.url | json}}\"}}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "hmac_sha256_query",
			IsSystem:         true,
		},
		{
			Type:             6,
			Name:             "Webhook",
			Desc:             "自定义 Webhook 推送",
			DemoInfo:         `{"webhook_url":"https://example.com/hook","method":"POST"}`,
			Icon:             "",
			ConfigSchema:     `{"fields":[{"key":"webhook_url","label":"Webhook地址","type":"string","required":true},{"key":"method","label":"请求方法","type":"select","options":["POST","GET"],"default":"POST"},{"key":"headers","label":"自定义请求头","type":"json","required":false},{"key":"sign_secret","label":"签名密钥","type":"string","required":false},{"key":"token","label":"Bearer Token","type":"string","required":false},{"key":"body_template","label":"自定义Body模板","type":"textarea","required":false,"placeholder":"使用 {{.content}} 引用消息内容"}]}`,
			PayloadTemplates: `{"text":"{\"content\":\"{{.content | json}}\"}"}`,
			DefaultHeaders:   `{"Content-Type":"application/json"}`,
			HttpMethod:       "POST",
			SignatureMethod:  "none",
			IsSystem:         true,
		},
	}

	// type 列有唯一索引：单条 upsert 语义（存在即全字段覆盖，三个驱动方言一致）
	updateCols := []string{
		"name", "desc", "demo_info", "icon", "config_schema", "payload_templates",
		"default_headers", "http_method", "signature_method", "is_system",
	}
	for i := range botTypes {
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "type"}},
			DoUpdates: clause.AssignmentColumns(updateCols),
		}).Create(&botTypes[i]).Error; err != nil {
			return err
		}
	}
	return nil
}

func SeedMsgTemplates(db *gorm.DB) error {
	var botTypes []models.BotType
	if err := db.Find(&botTypes).Error; err != nil {
		return err
	}

	for _, bt := range botTypes {
		if bt.PayloadTemplates == "" {
			continue
		}
		var templates map[string]string
		if err := json.Unmarshal([]byte(bt.PayloadTemplates), &templates); err != nil {
			continue
		}
		for msgType, content := range templates {
			name := bt.Name + "-" + msgType
			tmpl := models.MsgTemplate{
				Name:            name,
				TemplateContent: content,
				Description:     bt.Desc + " (" + msgType + ")",
				Category:        "custom",
				IsDefault:       true,
			}
			var existing models.MsgTemplate
			result := db.Where("name = ? AND is_default = ?", name, true).
				First(&existing)
			if result.Error == gorm.ErrRecordNotFound {
				if err := db.Create(&tmpl).Error; err != nil {
					return err
				}
			} else if result.Error == nil && existing.TemplateContent != content {
				if err := db.Model(&existing).Updates(map[string]interface{}{
					"template_content": content,
					"description":      tmpl.Description,
				}).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// commonTemplate 内置通用通知模板定义
type commonTemplate struct {
	Name        string
	Category    string
	Description string
	Variables   string // JSON: [{name,type,required,default,description}]
	Content     string
}

// commonTemplates 面向业务方的开箱即用模板集（按名称幂等播种，用户可编辑副本不受影响）
var commonTemplates = []commonTemplate{
	{
		Name:        "通用-标题正文通知",
		Category:    "notification",
		Description: "最常用的通用通知：标题 + 正文 + 可选跳转链接，适配所有通道",
		Variables:   `[{"name":"title","type":"string","required":true,"default":"","description":"通知标题"},{"name":"content","type":"string","required":true,"default":"","description":"通知正文"},{"name":"link","type":"string","required":false,"default":"","description":"详情链接（可选）"}]`,
		Content: `【{{.title}}】
{{.content}}
{{- if .link}}

详情: {{.link}}{{end}}`,
	},
	{
		Name:        "告警-触发通知",
		Category:    "alert",
		Description: "告警触发：按级别（P0/P1/其他）自动带 🚨🔥⚠️ 标识，适合 Alertmanager/自研监控接入",
		Variables:   `[{"name":"title","type":"string","required":true,"default":"","description":"告警标题（如 CPU 使用率过高）"},{"name":"level","type":"string","required":true,"default":"P1","description":"级别：P0/P1/P2"},{"name":"service","type":"string","required":true,"default":"","description":"受影响服务"},{"name":"description","type":"string","required":false,"default":"","description":"告警描述"},{"name":"time","type":"string","required":false,"default":"","description":"触发时间"},{"name":"link","type":"string","required":false,"default":"","description":"处理链接（可选）"}]`,
		Content: `{{if eq .level "P0"}}🚨{{else if eq .level "P1"}}🔥{{else}}⚠️{{end}} 【告警】{{.title}}
级别: {{.level}}
服务: {{.service}}
{{- if .description}}
描述: {{.description}}{{end}}
{{- if .time}}
时间: {{.time}}{{end}}
{{- if .link}}

处理: {{.link}}{{end}}`,
	},
	{
		Name:        "告警-恢复通知",
		Category:    "alert",
		Description: "告警恢复：✅ 标识，附带持续时长，与触发通知配对使用",
		Variables:   `[{"name":"title","type":"string","required":true,"default":"","description":"告警标题"},{"name":"service","type":"string","required":true,"default":"","description":"服务"},{"name":"duration","type":"string","required":false,"default":"","description":"持续时长（可选）"},{"name":"time","type":"string","required":false,"default":"","description":"恢复时间"}]`,
		Content: `✅ 【已恢复】{{.title}}
服务: {{.service}}
{{- if .duration}}
持续时长: {{.duration}}{{end}}
{{- if .time}}
恢复时间: {{.time}}{{end}}`,
	},
	{
		Name:        "发布-部署通知",
		Category:    "notification",
		Description: "服务发布/部署结果通知：按状态（成功/失败/进行中）自动带图标",
		Variables:   `[{"name":"service","type":"string","required":true,"default":"","description":"服务名"},{"name":"env","type":"string","required":true,"default":"prod","description":"环境：dev/test/prod"},{"name":"version","type":"string","required":true,"default":"","description":"版本号或镜像 tag"},{"name":"operator","type":"string","required":false,"default":"","description":"操作人"},{"name":"status","type":"string","required":true,"default":"成功","description":"状态：成功/失败/进行中"},{"name":"remark","type":"string","required":false,"default":"","description":"备注（可选）"},{"name":"time","type":"string","required":false,"default":"","description":"时间"}]`,
		Content: `{{if eq .status "失败"}}❌{{else if eq .status "成功"}}🚀{{else}}📦{{end}} 【发布】{{.service}} · {{.env}}
版本: {{.version}}
结果: {{.status}}
{{- if .operator}}
操作人: {{.operator}}{{end}}
{{- if .remark}}
备注: {{.remark}}{{end}}
{{- if .time}}
时间: {{.time}}{{end}}`,
	},
	{
		Name:        "任务-定时任务失败",
		Category:    "alert",
		Description: "定时任务失败告警：变量与 zeus task 回调 payload 对齐（taskName/error/httpStatus/durationMs）",
		Variables:   `[{"name":"taskName","type":"string","required":true,"default":"","description":"任务名"},{"name":"error","type":"string","required":false,"default":"","description":"错误信息"},{"name":"httpStatus","type":"string","required":false,"default":"","description":"HTTP 状态码（可选）"},{"name":"durationMs","type":"string","required":false,"default":"","description":"耗时毫秒（可选）"},{"name":"time","type":"string","required":false,"default":"","description":"时间"}]`,
		Content: `🔴 定时任务失败：{{.taskName}}
{{- if .error}}
错误: {{.error}}{{end}}
{{- if .httpStatus}}
HTTP 状态: {{.httpStatus}}{{end}}
{{- if .durationMs}}
耗时: {{.durationMs}}ms{{end}}
{{- if .time}}
时间: {{.time}}{{end}}`,
	},
	{
		Name:        "协作-待办提醒",
		Category:    "notification",
		Description: "待办/审批/工单提醒：负责人 + 截止时间 + 入口链接",
		Variables:   `[{"name":"title","type":"string","required":true,"default":"","description":"待办标题"},{"name":"content","type":"string","required":false,"default":"","description":"补充说明（可选）"},{"name":"owner","type":"string","required":true,"default":"","description":"负责人"},{"name":"deadline","type":"string","required":false,"default":"","description":"截止时间"},{"name":"link","type":"string","required":false,"default":"","description":"处理入口（可选）"}]`,
		Content: `📌 【待办提醒】{{.title}}
{{- if .content}}
{{.content}}{{end}}
负责人: {{.owner}}
{{- if .deadline}}
截止: {{.deadline}}{{end}}
{{- if .link}}

入口: {{.link}}{{end}}`,
	},
	{
		Name:        "报告-巡检日报",
		Category:    "report",
		Description: "每日巡检/值班报告骨架：配合内容源（天气等）与 zeus task 定时推送",
		Variables:   `[{"name":"title","type":"string","required":false,"default":"每日巡检报告","description":"报告标题"},{"name":"date","type":"string","required":true,"default":"","description":"报告日期"},{"name":"items","type":"string","required":true,"default":"","description":"巡检项明细（多行文本）"},{"name":"summary","type":"string","required":false,"default":"","description":"整体结论（可选）"}]`,
		Content: `📋 {{.title}} · {{.date}}

{{.items}}
{{- if .summary}}

结论: {{.summary}}{{end}}`,
	},
}

// SeedCommonTemplates 播种内置通用通知模板（幂等：按名称+内置标记，已存在则跳过，不覆盖用户修改）
func SeedCommonTemplates(db *gorm.DB) error {
	for _, ct := range commonTemplates {
		var existing models.MsgTemplate
		result := db.Where("name = ? AND is_default = ?", ct.Name, true).First(&existing)
		if result.Error == gorm.ErrRecordNotFound {
			tmpl := models.MsgTemplate{
				Name:            ct.Name,
				TemplateContent: ct.Content,
				Variables:       ct.Variables,
				Description:     ct.Description,
				Category:        ct.Category,
				IsDefault:       true,
			}
			if err := db.Create(&tmpl).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
