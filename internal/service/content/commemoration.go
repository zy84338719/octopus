package content

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

func Commemoration(ctx context.Context, str string) string {
	resp := CommemorationResp{}
	err := nnsutil.CallHTTP(ctx, "moyu-server", "GET", "/api/v2/life/commemoration/search", nil, &resp,
		nnsutil.WithQuery("keyword", str),
	)
	if err != nil {
		return fmt.Sprintf("获取纪念日失败: %v", err)
	}
	if resp.Code != 0 {
		return fmt.Sprintf("纪念日查询失败: %s", resp.Message)
	}
	if resp.Data.Text == "貌似出了问题" || resp.Data.Text == "" {
		return fmt.Sprintf("未找到关键词「%s」对应的纪念日", str)
	}
	return resp.Data.Text
}

func CommemorationRemind(ctx context.Context) string {
	resp := CommemorationRemindResp{}
	err := nnsutil.CallHTTP(ctx, "moyu-server", "GET", "/api/v2/life/commemoration/user/remind/check", nil, &resp)
	if err != nil {
		return fmt.Sprintf("获取纪念日提醒失败: %v", err)
	}
	if resp.Code != 0 {
		return fmt.Sprintf("纪念日提醒查询失败: %s", resp.Message)
	}
	if len(resp.Data) == 0 {
		return "今天没有需要提醒的纪念日"
	}

	var lines []string
	for _, item := range resp.Data {
		switch item.DateType {
		case 1:
			lines = append(lines, fmt.Sprintf("今天是「%s」的第 %d 天", item.Title, item.Days))
		case 2:
			lines = append(lines, fmt.Sprintf("距离「%s」还有 %d 天", item.Title, item.Days))
		case 3:
			if item.IsToday {
				lines = append(lines, fmt.Sprintf("今天是「%s」的生日!", item.Title))
			} else {
				lines = append(lines, fmt.Sprintf("距离「%s」的生日还有 %d 天", item.Title, item.Days))
			}
		case 4:
			if item.IsToday {
				lines = append(lines, fmt.Sprintf("今天是「%s」的纪念日!", item.Title))
			} else {
				lines = append(lines, fmt.Sprintf("距离「%s」还有 %d 天", item.Title, item.Days))
			}
		}
	}
	return strings.Join(lines, "\n")
}

type CommemorationResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Date     int    `json:"date"`
		DateType int    `json:"dateType"`
		Keyword  string `json:"keyword"`
		Text     string `json:"text"`
		Title    string `json:"title"`
	} `json:"data"`
}

type CommemorationRemindResp struct {
	Code    int                       `json:"code"`
	Message string                    `json:"message"`
	Data    []CommemorationRemindItem `json:"data"`
}

type CommemorationRemindItem struct {
	UserId   int64  `json:"userId"`
	AppName  string `json:"appName"`
	Keyword  string `json:"keyword"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	DateType int64  `json:"dateType"`
	Days     int    `json:"days"`
	IsToday  bool   `json:"isToday"`
}

func CommemorationRemindSubscribe(ctx context.Context, templateID string) string {
	path := "/internal/subscribe/commemoration/remind"
	resp := CommemorationRemindSubscribeResp{}
	err := nnsutil.CallHTTP(ctx, "wechat", "POST", path, nil, &resp,
		nnsutil.WithQuery("templateId", templateID),
	)
	if err != nil {
		return fmt.Sprintf("调用微信订阅消息推送失败: %v", err)
	}
	if resp.Code != 0 {
		return fmt.Sprintf("微信订阅消息推送失败: %s", resp.Message)
	}
	if resp.Data == nil {
		return "微信订阅消息推送无数据返回"
	}
	return fmt.Sprintf("推送完成: 总计%d条, 成功%d条, 失败%d条", resp.Data.Total, resp.Data.Success, resp.Data.Failed)
}

type CommemorationRemindSubscribeResp struct {
	Code    int                               `json:"code"`
	Message string                            `json:"message"`
	Data    *CommemorationRemindSubscribeData `json:"data"`
}

type CommemorationRemindSubscribeData struct {
	Total   int `json:"total"`
	Success int `json:"success"`
	Failed  int `json:"failed"`
}

func (r *CommemorationRemindResp) UnmarshalJSON(data []byte) error {
	type Alias CommemorationRemindResp
	aux := &struct {
		Data json.RawMessage `json:"data"`
		*Alias
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if len(aux.Data) > 0 && string(aux.Data) != "null" {
		return json.Unmarshal(aux.Data, &r.Data)
	}
	return nil
}
