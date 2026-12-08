package content

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/oekit/pkg/timex"
	"github.com/zy84338719/octopus/internal/nnsutil"
)

func LimitCar(ctx context.Context, city string) string {
	car, err := getLimitCar(ctx, city)
	if err != nil {
		return fmt.Sprintf("🚗 获取限行信息失败: %v", err)
	}
	if len(car) == 0 {
		return "🚗 今日不限行"
	}
	for _, v := range car {
		if v.TimeInfo.IsZero() {
			continue
		}
		if v.TimeInfo.Weekday() == time.Sunday || v.TimeInfo.Weekday() == time.Saturday {
			break
		}
		if time.Since(v.TimeInfo).Hours() < 24 && v.TimeInfo.Weekday() == time.Now().Weekday() {
			return fmt.Sprintf("🚗 限行尾号: %s", v.LimitedNumber)
		}
	}
	return "🚗 今日不限行"
}

type crawlerLimitCarResp struct {
	Code    int            `json:"code"`
	Data    []limitCarData `json:"data"`
	Message string         `json:"message"`
}

func getLimitCar(ctx context.Context, city string) ([]limitCarData, error) {
	var wrapper crawlerLimitCarResp
	err := nnsutil.CallHTTP(ctx, "crawler", "POST", "/api/v2/life/traffic-restriction", nil, &wrapper,
		nnsutil.WithQuery("city", city),
	)
	if err != nil {
		log.CtxErrorf(ctx, "请求限行遇到错误 %+v", err)
		return nil, err
	}
	if wrapper.Code != 0 {
		log.CtxErrorf(ctx, "请求限行返回错误码 %d: %s", wrapper.Code, wrapper.Message)
		return nil, fmt.Errorf("限行查询失败: %s", wrapper.Message)
	}
	return wrapper.Data, nil
}

func parseTime(s string) time.Time {
	t, _ := timex.ParseFirst(s,
		time.RFC3339,
		"2006-01-02 15:04:05 +0000 UTC",
		"2006-01-02 15:04:05.999999999 -0700 MST",
	)
	return t
}

type limitCarData struct {
	TimeInfo      time.Time `json:"TimeInfo"`
	LimitedTime   string    `json:"limitedTime"`
	LimitedWeek   string    `json:"limitedWeek"`
	LimitedNumber string    `json:"limitedNumber"`
	WeekInfo      int       `json:"weekInfo"`
	Number        []int     `json:"number"`
}

func (l *limitCarData) UnmarshalJSON(data []byte) error {
	type Alias struct {
		TimeInfo      string `json:"TimeInfo"`
		LimitedTime   string `json:"limitedTime"`
		LimitedWeek   string `json:"limitedWeek"`
		LimitedNumber string `json:"limitedNumber"`
		WeekInfo      int    `json:"weekInfo"`
		Number        []int  `json:"number"`
	}
	var a Alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	l.LimitedTime = a.LimitedTime
	l.LimitedWeek = a.LimitedWeek
	l.LimitedNumber = a.LimitedNumber
	l.WeekInfo = a.WeekInfo
	l.Number = a.Number
	l.TimeInfo = parseTime(a.TimeInfo)
	return nil
}
