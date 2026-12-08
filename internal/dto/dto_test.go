package dto

// 响应契约单测：锁定 model → response 的非显而易见字段映射与脱敏行为。
// 改动字段映射时这里的断言就是契约变更提示。

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zy84338719/octopus/internal/models"
)

func TestFromChannel(t *testing.T) {
	now := time.Now()
	ch := &models.Channel{Name: "飞书群机器人", Type: "feishu_bot", Uid: "user-42", Status: 1}
	ch.CreatedAt = now
	ch.UpdatedAt = now
	r := FromChannel(ch)
	assert.NotNil(t, r)
	assert.Equal(t, "user-42", r.CreatorId, "Uid 映射为 CreatorId（非显而易见）")
	assert.Equal(t, "feishu_bot", r.Type)
	assert.Equal(t, now.Format("2006-01-02 15:04:05"), r.CreatedAt)

	assert.Nil(t, FromChannel(nil), "nil 入参返回 nil 不 panic")
}

func TestFromSendLogSecurityMasking(t *testing.T) {
	lg := &models.SendLog{
		WebhookUrl:   "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=secret-key-123&other=ok",
		ResponseBody: strings.Repeat("x", 3000),
	}
	r := FromSendLog(lg)
	assert.NotContains(t, r.WebhookUrl, "secret-key-123", "query 中的 key 必须脱敏")
	assert.Contains(t, r.WebhookUrl, "key=%2A%2A%2A", "掩码 *** 经 Query.Encode 转为 URL 编码形态")
	assert.Contains(t, r.WebhookUrl, "other=ok", "非敏感参数保留")
	assert.Less(t, len(r.ResponseBody), 3000, "ResponseBody 超长必须截断")

	// 无 query 的 URL 原样透传
	r2 := FromSendLog(&models.SendLog{WebhookUrl: "https://example.com/hook"})
	assert.Equal(t, "https://example.com/hook", r2.WebhookUrl)
}

func TestFromSendLogList(t *testing.T) {
	logs := []*models.SendLog{{ChannelName: "a"}, {ChannelName: "b"}}
	got := FromSendLogList(logs)
	assert.Len(t, got, 2)
	assert.Equal(t, "b", got[1].ChannelName)
	assert.Empty(t, FromSendLogList(nil))
}

func TestFromTaskTimer(t *testing.T) {
	tk := &models.TaskTimer{Name: "日报", JobKey: "jk-1", Uid: "user-7"}
	r := FromTaskTimer(tk, 1690000000000)
	assert.NotNil(t, r)
	assert.Equal(t, "user-7", r.Username, "Uid 映射为 Username")
	assert.Equal(t, int64(1690000000000), r.TriggerTime)

	assert.Nil(t, FromTaskTimer(nil, 0))
}

// FromTaskTimerList 的 triggerTimeMap 值是「非数字字符混杂的毫秒串」，
// 逐字符提取数字拼回 int64（容错非数字字符）
func TestFromTaskTimerListTriggerTimeParsing(t *testing.T) {
	tasks := []*models.TaskTimer{{JobKey: "jk-1"}, {JobKey: "jk-2"}, {JobKey: "jk-3"}}
	m := map[string]string{
		"jk-1": "1690000000000",
		"jk-2": "2026-10-03 08:00:00", // 混杂非数字 → 提取数字部分
		"jk-3": "",                    // 空 → 0
	}
	got := FromTaskTimerList(tasks, m)
	assert.Equal(t, int64(1690000000000), got[0].TriggerTime)
	assert.Greater(t, got[1].TriggerTime, int64(0), "混杂字符串应提取数字拼接")
	assert.Equal(t, int64(0), got[2].TriggerTime)
	assert.Equal(t, int64(0), FromTaskTimerList(tasks, nil)[0].TriggerTime)
}

func TestFromBotTypeList(t *testing.T) {
	types := []models.BotType{{Name: "飞书"}, {Name: "企微"}}
	got := FromBotTypeList(types)
	assert.Len(t, got, 2)
	assert.Equal(t, "企微", got[1].Name)
	assert.Nil(t, FromBotType(nil))
}

func TestFromMsgTemplateList(t *testing.T) {
	tmpls := []*models.MsgTemplate{{Name: "告警"}, {Name: "日报"}}
	got := FromMsgTemplateList(tmpls)
	assert.Len(t, got, 2)
	assert.Nil(t, FromMsgTemplate(nil))
}
