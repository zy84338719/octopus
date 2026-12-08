package content

import (
	"context"
	"fmt"
	"strings"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

type jinjiaItem struct {
	Name   string `json:"name"`
	Price  string `json:"price"`
	Ratio  string `json:"ratio"`
	Status string `json:"status"`
}

type crawlerJinjiaResp struct {
	Code    int          `json:"code"`
	Data    []jinjiaItem `json:"data"`
	Message string       `json:"message"`
}

func Jinjia(ctx context.Context, config interface{}) string {
	var wrapper crawlerJinjiaResp
	err := nnsutil.CallHTTP(ctx, "crawler", "GET", "/api/v2/finance/gold-price", nil, &wrapper)
	if err != nil {
		return fmt.Sprintf("请求金价数据失败: %v", err)
	}
	if wrapper.Code != 0 {
		return fmt.Sprintf("获取金价失败: %s", wrapper.Message)
	}
	if len(wrapper.Data) == 0 {
		return "暂无金价数据"
	}

	var sb strings.Builder
	for _, item := range wrapper.Data {
		trend := "↑"
		if item.Status == "down" {
			trend = "↓"
		}
		sb.WriteString(fmt.Sprintf("%s: %s元/克 %s %s<br>", item.Name, item.Price, item.Ratio, trend))
	}
	return sb.String()
}
