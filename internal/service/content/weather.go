package content

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

var log = logx.NewSlogLogger("octopus")

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func Weather(ctx context.Context, city string) string {
	w := weatherReq{Uri: fmt.Sprintf("/qweather/now/%s", city)}
	var wrapper crawlerV2Resp
	err := nnsutil.CallHTTP(ctx, "crawler", "POST", "/api/v2/tools/aggregate/feed", w, &wrapper)
	if err != nil {
		log.Errorf("weather request error: %v", err)
		return "🥹 出错了"
	}
	if wrapper.Code != 0 {
		return "🥹出错了 天气获取失败"
	}

	var dataWrapper struct {
		Data infoObject `json:"data"`
	}
	if err = json.Unmarshal(wrapper.Data, &dataWrapper); err != nil {
		return "🥹出错了 天气解析失败"
	}

	fieldsMap := fieldsToMap(dataWrapper.Data.Fields)
	itemsJSON := fieldsMap["Items"]
	if itemsJSON == "" {
		return "🥹出错了 天气数据为空"
	}

	var items []weatherItem
	if err = json.Unmarshal([]byte(itemsJSON), &items); err != nil {
		return "🥹出错了 天气解析失败"
	}
	if len(items) == 0 {
		return "🥹出错了 天气数据为空"
	}

	return stripHtmlTagsAndFormat(city + "\\n" + items[0].Description)
}

func stripHtmlTagsAndFormat(input string) string {
	input = strings.ReplaceAll(input, "<br>", "\\n")
	output := htmlTagRe.ReplaceAllString(input, "")
	return output
}

type weatherReq struct {
	Uri     string `json:"uri"`
	Foreign bool   `json:"foreign"`
}

type weatherItem struct {
	Title           string    `json:"Title"`
	Description     string    `json:"Description"`
	Link            string    `json:"Link"`
	Published       string    `json:"Published"`
	PublishedParsed time.Time `json:"PublishedParsed"`
	Guid            string    `json:"GUID"`
}
