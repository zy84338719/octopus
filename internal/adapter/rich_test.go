package adapter

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseRichDoc(t *testing.T) {
	md := `# 发布通知

- 服务: octopus
- **版本**: v1.2.0
一些正文说明
[查看详情](https://example.com)
[回滚](https://example.com/rollback)

尾随正文`

	doc := ParseRichDoc(md)
	assert.Equal(t, "发布通知", doc.Title)
	assert.Equal(t, [][2]string{{"服务", "octopus"}, {"版本", "v1.2.0"}}, doc.Fields)
	assert.Len(t, doc.Buttons, 2)
	assert.Equal(t, "查看详情", doc.Buttons[0].Text)
	assert.Equal(t, "https://example.com/rollback", doc.Buttons[1].URL)
	// 正文保留（不含标题/字段/按钮行，空行跳过）
	assert.Equal(t, []string{"一些正文说明", "尾随正文"}, doc.Body)
	assert.False(t, doc.IsEmpty())
}

func TestParseRichDocNoTitle(t *testing.T) {
	doc := ParseRichDoc("首行不是标题\n- a: 1")
	assert.Equal(t, "", doc.Title)
	assert.Equal(t, []string{"首行不是标题"}, doc.Body)
	assert.Equal(t, [][2]string{{"a", "1"}}, doc.Fields)
}

func TestParseRichDocEmpty(t *testing.T) {
	assert.True(t, ParseRichDoc("").IsEmpty())
	assert.True(t, ParseRichDoc("   \n\n  ").IsEmpty())
}

func TestParseRichDocButtonCap(t *testing.T) {
	md := "[a](http://a)\n[b](http://b)\n[c](http://c)\n[d](http://d)"
	doc := ParseRichDoc(md)
	assert.Len(t, doc.Buttons, 3, "按钮最多 3 个")
}

func TestFeishuBuildCard(t *testing.T) {
	a := NewFeishuAppAdapter()

	card, ok := a.BuildCard("# 发布\n- 服务: octopus\n正文\n[详情](https://e.com)")
	assert.True(t, ok)

	var m map[string]interface{}
	assert.Nil(t, json.Unmarshal([]byte(card), &m))
	header, ok := m["header"].(map[string]interface{})
	assert.True(t, ok)
	title := header["title"].(map[string]interface{})
	assert.Equal(t, "发布", title["content"])
	assert.Equal(t, "interactive", a.CardMsgType())

	elements := m["elements"].([]interface{})
	assert.Len(t, elements, 3) // 字段 div + 正文 div + action

	// 空内容回退
	_, ok = a.BuildCard("   ")
	assert.False(t, ok)
}
