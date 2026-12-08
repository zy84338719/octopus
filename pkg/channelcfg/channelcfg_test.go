package channelcfg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestGetSensitiveFieldsRegistry 锁定敏感字段登记表（安全契约三点对称的基准）：
// 每种类型的返回指针必须恰好指向其登记的敏感字段——多登记会误加密，漏登记会明文落库。
// 新增通道类型时必须同步更新本表（AGENTS.md「安全基线」）。
func TestGetSensitiveFieldsRegistry(t *testing.T) {
	// 类型 → 该类型下应被登记的敏感字段标记
	cases := map[string][]string{
		"webhook":       {"sign_secret", "token"},
		"email":         {"password"},
		"sms":           {"access_key", "access_secret"},
		"wechat_mp":     {"app_secret"},
		"wechat_app":    {"secret"},
		"dingtalk_work": {"app_secret_dt"},
		"feishu_app":    {"app_secret"},
		"openclaw":      {"hook_token"},
		"wecom_bot":     {"bot_secret"},
		"dingtalk_bot":  {"access_token", "sign_secret"},
		"weixin_claw":   {"bot_token"},
		"slack":         {"bot_token"},
		"telegram":      {"bot_token"},
		"discord":       {"bot_token"},
		"feishu_bot":    {"sign_secret"},
		"onebot":        {"access_token"},
		"qq_official":   {"app_secret"},
		"line":          {"channel_access_token"},
		"kook":          {"token"},
		"matrix":        {"access_token"},
		"mattermost":    {"access_token"},
		"satori":        {"token"},
	}

	// 全字段打上唯一标记，返回的指针解引用后必须等于对应标记
	markers := map[string]string{
		"sign_secret": "v-sign", "token": "v-token", "password": "v-pass",
		"access_key": "v-ak", "access_secret": "v-as", "app_secret": "v-appsec",
		"secret": "v-sec", "app_secret_dt": "v-dt", "hook_token": "v-hook",
		"bot_secret": "v-botsec", "access_token": "v-at", "bot_token": "v-bt",
		"channel_access_token": "v-cat",
	}
	var c ChannelConfig
	c.SignSecret = markers["sign_secret"]
	c.Token = markers["token"]
	c.Password = markers["password"]
	c.AccessKey = markers["access_key"]
	c.AccessSecret = markers["access_secret"]
	c.AppSecret = markers["app_secret"]
	c.Secret = markers["secret"]
	c.AppSecretDT = markers["app_secret_dt"]
	c.HookToken = markers["hook_token"]
	c.BotSecret = markers["bot_secret"]
	c.AccessToken = markers["access_token"]
	c.BotToken = markers["bot_token"]
	c.ChannelAccessToken = markers["channel_access_token"]

	for channelType, wantFields := range cases {
		fields := c.GetSensitiveFields(channelType)
		if !assert.Len(t, fields, len(wantFields), "type %s 登记数量不符", channelType) {
			continue
		}
		// 解引用比对：指针必须精确指向登记表声明的字段（经标记值判定，而非地址）
		wantVals := make([]string, 0, len(wantFields))
		for _, name := range wantFields {
			wantVals = append(wantVals, markers[name])
		}
		got := make([]string, 0, len(fields))
		for _, f := range fields {
			assert.NotNil(t, f, "type %s 出现 nil 字段", channelType)
			got = append(got, *f)
		}
		assert.ElementsMatch(t, wantVals, got, "type %s 登记字段不符", channelType)
	}
}

// TestGetSensitiveFieldsIngestPlaintext 入向接入通道的 token 是 URL 路径凭证，
// 设计上明文存储（需拼进推送 URL 回显），不参与加密——登记为空是刻意的。
func TestGetSensitiveFieldsIngestPlaintext(t *testing.T) {
	for _, t2 := range []string{"prometheus", "zeus", "agent"} {
		assert.Nil(t, (&ChannelConfig{}).GetSensitiveFields(t2), "type %s 应保持明文", t2)
	}
	assert.Nil(t, (&ChannelConfig{}).GetSensitiveFields("unknown-type"))
}

func TestMergeMasked(t *testing.T) {
	saved := &ChannelConfig{BotToken: "real-token", SignSecret: "real-sign"}
	incoming := &ChannelConfig{BotToken: "ok_****", SignSecret: "ok_****"}

	incoming.MergeMasked(saved, "telegram")
	assert.Equal(t, "real-token", incoming.BotToken, "掩码字段应回填已保存值")
	// telegram 不登记 SignSecret：保持掩码原样，不被回填
	assert.Equal(t, "ok_****", incoming.SignSecret)

	// 非掩码值不动
	fresh := &ChannelConfig{BotToken: "new-token"}
	fresh.MergeMasked(saved, "telegram")
	assert.Equal(t, "new-token", fresh.BotToken)
}

func TestParse(t *testing.T) {
	cfg, err := Parse("")
	assert.Nil(t, err)
	assert.NotNil(t, cfg)

	cfg, err = Parse(`{"webhook_url":"https://example.com/hook","bot_type_id":3}`)
	assert.Nil(t, err)
	assert.Equal(t, "https://example.com/hook", cfg.WebhookUrl)
	assert.Equal(t, uint(3), cfg.BotTypeId)

	_, err = Parse("{not json")
	assert.NotNil(t, err)
	assert.Contains(t, err.Error(), "invalid channel config")
}
