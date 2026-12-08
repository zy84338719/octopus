package content

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/oekit/pkg/stringx"
	"github.com/zy84338719/octopus/internal/nnsutil"
)

func Zhishu(ctx context.Context, config interface{}) string {
	configMap := map[string]interface{}{}
	b, err := json.Marshal(config)
	if err != nil {
		return fmt.Sprintf("解析配置失败: %v", err)
	}
	if err = json.Unmarshal(b, &configMap); err != nil {
		return fmt.Sprintf("解析配置失败: %v", err)
	}
	codesStr := ""
	if v, ok := configMap["codes"]; ok {
		if s, ok2 := v.(string); ok2 {
			codesStr = s
		}
	}
	filterCodes := map[string]bool{}
	if codesStr != "" {
		for _, c := range stringx.SplitByComma(codesStr) {
			c = strings.TrimSpace(c)
			if c != "" {
				filterCodes[c] = true
			}
		}
	}

	var wrapper struct {
		Code    int          `json:"code"`
		Data    []ZhishuData `json:"data"`
		Message string       `json:"message"`
	}
	err = nnsutil.CallHTTP(ctx, "crawler", "GET", "/api/v2/finance/stock-market", nil, &wrapper)
	if err != nil {
		return fmt.Sprintf("请求指数数据失败: %v", err)
	}
	if wrapper.Code != 0 {
		return fmt.Sprintf("获取指数失败: %s", wrapper.Message)
	}
	if len(wrapper.Data) == 0 {
		return "暂无指数数据"
	}

	var sb strings.Builder
	for _, d := range wrapper.Data {
		if len(filterCodes) > 0 && !filterCodes[d.Code] {
			continue
		}
		trend := d.Trend
		sb.WriteString(fmt.Sprintf("%s %.2f %+.2f%% %+.2f %s<br>",
			d.Name, d.ClosePrice, d.ChangeRate, d.ChangeAmount, trend))
	}
	result := sb.String()
	if result == "" {
		return "未找到匹配的指数代码"
	}
	return result
}

type crawlerV2Resp struct {
	Code    int             `json:"code"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

type infoField struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type infoObject struct {
	Fields []infoField `json:"fields"`
}

func fieldsToMap(fields []infoField) map[string]string {
	m := make(map[string]string, len(fields))
	for _, f := range fields {
		m[f.Key] = f.Value
	}
	return m
}

type ZhishuData struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	ClosePrice   float64 `json:"close_price"`
	ChangeRate   float64 `json:"change_rate"`
	ChangeAmount float64 `json:"change_amount"`
	Trend        string  `json:"trend"`
}
