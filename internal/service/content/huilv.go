package content

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/internal/nnsutil"
)

type exchangeRateItem struct {
	CurrencyName       string `json:"currency_name"`
	SpotBuyPrice       string `json:"spot_buy_price"`
	SpotCashBuyPrice   string `json:"spot_cash_buy_price"`
	SpotSellPrice      string `json:"spot_sell_price"`
	SpotCashSellPrice  string `json:"spot_cash_sell_price"`
	BOCConversionPrice string `json:"boc_conversion_price"`
	PublishDate        string `json:"publish_date"`
	PublishTime        string `json:"publish_time"`
}

type crawlerHuilvResp struct {
	Code    int               `json:"code"`
	Data    *exchangeRateItem `json:"data"`
	Message string            `json:"message"`
}

func Huilv(ctx context.Context, config interface{}) string {
	configMap := map[string]interface{}{}
	if m, ok := config.(map[string]interface{}); ok {
		configMap = m
	}
	currency := ""
	if v, ok := configMap["currency"]; ok {
		if s, ok2 := v.(string); ok2 {
			currency = s
		}
	}
	if currency == "" {
		currency = "美元"
	}

	var wrapper crawlerHuilvResp
	err := nnsutil.CallHTTP(ctx, "crawler", "POST", "/api/v2/finance/exchange-rate",
		map[string]string{"currency": currency}, &wrapper)
	if err != nil {
		return fmt.Sprintf("请求汇率数据失败: %v", err)
	}
	if wrapper.Code != 0 {
		return fmt.Sprintf("获取汇率失败: %s", wrapper.Message)
	}
	if wrapper.Data == nil {
		return fmt.Sprintf("未找到货币 %s 的汇率数据", currency)
	}

	d := wrapper.Data
	return fmt.Sprintf("%s 买入: %s 卖出: %s 折算: %s 更新: %s<br>",
		d.CurrencyName, d.SpotBuyPrice, d.SpotSellPrice, d.BOCConversionPrice, d.PublishDate)
}
