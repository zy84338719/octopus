package content

// 纯逻辑单测：内容源的解析/格式化辅助函数（外网抓取函数不在覆盖范围）。

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestStripHtmlTagsAndFormat(t *testing.T) {
	assert.Equal(t, "北京\\n晴 25℃", stripHtmlTagsAndFormat("北京<br>晴 <b>25℃</b>"))
	assert.Equal(t, "无标签文本", stripHtmlTagsAndFormat("无标签文本"))
	// <br> 先替换为字面 \n、后剥标签——纯标签包裹的 <br> 会残留 \n（实际形态如此，锁定防回归）
	assert.Equal(t, "\\n", stripHtmlTagsAndFormat("<p><br></p>"))
}

func TestParseTimeLimitCar(t *testing.T) {
	// RFC3339
	assert.Equal(t, "2026-10-03T08:00:00Z", parseTime("2026-10-03T08:00:00Z").UTC().Format(time.RFC3339))
	// Go time.Time String() 形态
	got := parseTime("2026-10-03 08:00:00 +0000 UTC")
	assert.False(t, got.IsZero())
	assert.Equal(t, "2026-10-03 08:00:00 +0000 UTC", got.UTC().Format("2006-01-02 15:04:05 -0700 MST"))
	// 全部格式不匹配 → 零值
	assert.True(t, parseTime("not-a-time").IsZero())
}

func TestLimitCarDataUnmarshal(t *testing.T) {
	raw := `{"TimeInfo":"2026-10-03 00:00:00 +0000 UTC","limitedTime":"07:00-20:00","limitedWeek":"周六","limitedNumber":"4和9","weekInfo":6,"number":[4,9]}`
	var l limitCarData
	assert.Nil(t, json.Unmarshal([]byte(raw), &l))
	assert.Equal(t, "4和9", l.LimitedNumber)
	assert.Equal(t, []int{4, 9}, l.Number)
	assert.Equal(t, 6, l.WeekInfo)
	assert.False(t, l.TimeInfo.IsZero(), "TimeInfo 字符串应被解析为 time.Time")
}

func TestFieldsToMap(t *testing.T) {
	got := fieldsToMap([]infoField{{Key: "城市", Value: "北京"}, {Key: "温度", Value: "25℃"}})
	assert.Equal(t, map[string]string{"城市": "北京", "温度": "25℃"}, got)
	assert.Empty(t, fieldsToMap(nil))
}

func TestConvertToStringSlice(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, convertToStringSlice([]string{"a", "b"}))
	// 数字列表无法 unmarshal 成 []string → nil（调用方按空列表处理）
	assert.Nil(t, convertToStringSlice([]int{1, 2}))
	assert.Nil(t, convertToStringSlice(nil))
	assert.Nil(t, convertToStringSlice(123)) // 非列表 → nil 不 panic
}

func TestBeginningOfWeek(t *testing.T) {
	got := beginningOfWeek()
	assert.Equal(t, time.Monday, got.Weekday())
	assert.Equal(t, 0, got.Hour())
	assert.Equal(t, 0, got.Minute())
	assert.Equal(t, 0, got.Second())
}

func TestWeekdayMapComplete(t *testing.T) {
	for d := time.Sunday; d <= time.Saturday; d++ {
		assert.NotEmpty(t, WeekdayMap[d.String()], "缺少 %s 的中文映射", d)
	}
	assert.Len(t, WeekdayMap, 7)
}

func TestCommemorationRemindRespUnmarshal(t *testing.T) {
	// data 为内嵌数组（CommemorationRemindItem 列表）
	var r CommemorationRemindResp
	assert.Nil(t, json.Unmarshal([]byte(`{"code":200,"data":[{"userId":1,"keyword":"生日"}],"total":1}`), &r))
	assert.Equal(t, 200, r.Code)
	assert.Len(t, r.Data, 1)
	assert.Equal(t, "生日", r.Data[0].Keyword)

	// data 为 null / 缺失：不报错、Data 零值
	r2 := CommemorationRemindResp{}
	assert.Nil(t, json.Unmarshal([]byte(`{"code":500,"data":null}`), &r2))
	assert.Equal(t, 500, r2.Code)
	assert.Empty(t, r2.Data)

	r3 := CommemorationRemindResp{}
	assert.Nil(t, json.Unmarshal([]byte(`{"code":200}`), &r3))
	assert.Equal(t, 200, r3.Code)
}
