package content

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

func HotInfo(ctx context.Context, class string) string {
	var wrapper hotnewsListV2Resp
	err := nnsutil.CallHTTP(ctx, "crawler", "GET", "/api/v2/life/hotnews/list", nil, &wrapper,
		nnsutil.WithQuery("typeId", class),
	)
	if err != nil {
		log.Errorf("请求今日热榜遇到错误 %+v", err)
		return fmt.Sprintf("获取热榜失败: %v", err)
	}
	if wrapper.Code != 0 {
		log.Errorf("请求今日热榜返回错误 code=%d msg=%s", wrapper.Code, wrapper.Message)
		return fmt.Sprintf("获取热榜失败（%s）: %s", class, wrapper.Message)
	}
	if len(wrapper.Data.Items) == 0 {
		return fmt.Sprintf("暂无「%s」热榜数据", class)
	}

	value := ""
	for i, v := range wrapper.Data.Items {
		value += fmt.Sprintf("<br> [%s](%s)", v.Title, v.Url)
		if i >= 9 {
			break
		}
	}
	return value
}

type hotnewsListV2Resp struct {
	Code    int             `json:"code"`
	Data    hotnewsListData `json:"data"`
	Message string          `json:"message"`
}

type hotnewsListData struct {
	TypeId      string        `json:"typeId"`
	DisplayName string        `json:"displayName"`
	EnName      string        `json:"enName"`
	Items       []hotnewsItem `json:"items"`
	CrawlTime   int64         `json:"crawlTime"`
	TotalCount  int           `json:"totalCount"`
}

type hotnewsItem struct {
	Rank     int    `json:"rank"`
	Title    string `json:"title"`
	Url      string `json:"url"`
	Category string `json:"category"`
	HotScore int    `json:"hotScore"`
	IsTopic  bool   `json:"isTopic"`
}
