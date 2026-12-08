package content

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/oekit/pkg/timex"
	"github.com/zy84338719/octopus/internal/infra"

	"github.com/redis/go-redis/v9"
)

var cnLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

func Now(format string) string {
	return time.Now().In(cnLoc).Format(format)
}

func Weekday(en bool) string {
	if en {
		return time.Now().In(cnLoc).Weekday().String()
	}
	return WeekdayMap[time.Now().In(cnLoc).Weekday().String()]
}

var WeekdayMap = map[string]string{
	"Sunday":    "星期日",
	"Monday":    "星期一",
	"Tuesday":   "星期二",
	"Wednesday": "星期三",
	"Thursday":  "星期四",
	"Friday":    "星期五",
	"Saturday":  "星期六",
}

func convertToStringSlice(data interface{}) []string {
	if data == nil {
		return nil
	}
	b, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	var result []string
	if err = json.Unmarshal(b, &result); err != nil {
		return nil
	}
	return result
}

// beginningOfWeek 本周一 00:00（东八区）；周起始计算单源委托
// oekit/pkg/timex.BeginningOfWeek（此前手写 Weekday 归一是同族第 N 份）。
func beginningOfWeek() time.Time {
	return timex.BeginningOfWeek(time.Now().In(cnLoc), time.Monday)
}

func List(ctx context.Context, data interface{}, key string, cycle string) string {
	dataList := convertToStringSlice(data)
	if len(dataList) == 0 {
		return "列表内容为空，请在配置中添加至少一条数据"
	}

	result, err := infra.Redis.Get(ctx, key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return ""
	}
	redisData := SpecialRedisData{}
	if result != "" {
		if err = json.Unmarshal([]byte(result), &redisData); err != nil {
			return ""
		}
	}
	if redisData.Count < 0 || redisData.Count >= len(dataList) {
		redisData.Count = 0
	}

	now := time.Now().In(cnLoc)
	expire := time.Hour * 144 * 4 * 12
	flag := false
	switch cycle {
	case "day":
		if result == "" || redisData.UpdateTime.In(cnLoc).Format("2006-01-02") != now.Format("2006-01-02") {
			flag = true
			expire = time.Hour * 24 * 7
		}
	case "weekly":
		if result == "" || (redisData.UpdateTime.In(cnLoc).Sub(beginningOfWeek()) < 0) {
			flag = true
			expire = time.Hour * 144 * 4
		}
	case "monthly":
		if result == "" || redisData.UpdateTime.In(cnLoc).Month() != now.Month() {
			flag = true
			expire = time.Hour * 144 * 4 * 12
		}
	}
	if flag {
		redisData.Count++
		if redisData.Count >= len(dataList) {
			redisData.Count = 0
		}
		redisData.UpdateTime = time.Now()
		m, _ := json.Marshal(redisData)
		if _, err := infra.Redis.Set(ctx, key, string(m), expire).Result(); err != nil {
			return ""
		}
	}
	return dataList[redisData.Count]
}

type SpecialRedisData struct {
	Count      int       `json:"count"`
	UpdateTime time.Time `json:"updateTime"`
}
