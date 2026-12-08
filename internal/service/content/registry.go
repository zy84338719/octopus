package content

import (
	"context"
	"fmt"

	pkgerrors "github.com/oekit/pkg/errors"

	"github.com/zy84338719/octopus/pkg"
)

// DataSourceFunc 数据源执行函数类型
type DataSourceFunc func(ctx context.Context, config map[string]interface{}) (string, error)

// DataSourceRegistry 数据源注册中心
type DataSourceRegistry struct {
	sources map[string]*ContentSource
	funcs   map[string]DataSourceFunc
	order   []string // 保持注册顺序
}

var globalRegistry = &DataSourceRegistry{
	sources: make(map[string]*ContentSource),
	funcs:   make(map[string]DataSourceFunc),
}

// Register 注册数据源（元数据 + 执行函数）
func Register(source ContentSource, fn DataSourceFunc) {
	globalRegistry.sources[source.Type] = &source
	globalRegistry.funcs[source.Type] = fn
	globalRegistry.order = append(globalRegistry.order, source.Type)
}

// GetAllSources 获取所有注册的数据源（保持注册顺序）
func GetAllSources() []ContentSource {
	result := make([]ContentSource, 0, len(globalRegistry.order))
	for _, key := range globalRegistry.order {
		if s, ok := globalRegistry.sources[key]; ok {
			result = append(result, *s)
		}
	}
	return result
}

// ExecuteSource 执行指定类型的数据源，返回结果字符串
func ExecuteSource(ctx context.Context, sourceType string, config map[string]interface{}) (result string, err error) {
	fn, ok := globalRegistry.funcs[sourceType]
	if !ok {
		return "", pkg.NewBadRequest(fmt.Sprintf("unsupported content source: %s", sourceType))
	}
	// 捕获内容源函数中任何 panic，转为友好错误返回（Recovered 保 panic 身份，
	// errors.Is/As 可透传，core#136 口径）
	defer func() {
		if perr := pkgerrors.Recovered(recover()); perr != nil {
			result = ""
			err = fmt.Errorf("内容源 %s 执行异常: %w", sourceType, perr)
		}
	}()
	return fn(ctx, config)
}

// getString 从 config 中提取字符串值，不存在或空则返回 defaultVal
func getString(config map[string]interface{}, key, defaultVal string) string {
	if v, ok := config[key]; ok {
		if s, ok2 := v.(string); ok2 && s != "" {
			return s
		}
	}
	return defaultVal
}

// getBool 从 config 中提取布尔值
func getBool(config map[string]interface{}, key string, defaultVal bool) bool {
	if v, ok := config[key]; ok {
		switch t := v.(type) {
		case bool:
			return t
		case string:
			return t == "true"
		}
	}
	return defaultVal
}

func init() {
	// now — 当前时间
	Register(ContentSource{
		Type:            "now",
		Name:            "当前时间",
		Description:     "获取当前时间，支持自定义格式（Go time layout）",
		Category:        "时间",
		SampleOutput:    "2006-01-02 15:04:05",
		TemplateSnippet: ".now",
		ConfigFields: []ConfigField{
			{
				Key:     "format",
				Label:   "时间格式",
				Type:    "string",
				Default: "2006-01-02 15:04:05",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		format := getString(config, "format", "2006-01-02 15:04:05")
		return Now(format), nil
	})

	// weekday — 星期几
	Register(ContentSource{
		Type:            "weekday",
		Name:            "星期几",
		Description:     "获取当前是星期几，可选中文或英文",
		Category:        "时间",
		SampleOutput:    "星期三",
		TemplateSnippet: ".weekday",
		ConfigFields: []ConfigField{
			{
				Key:     "en",
				Label:   "语言",
				Type:    "select",
				Options: []string{"false", "true"},
				Default: "false",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		en := getBool(config, "en", false)
		return Weekday(en), nil
	})

	// weather — 天气信息
	Register(ContentSource{
		Type:            "weather",
		Name:            "天气信息",
		Description:     "获取指定城市当前天气，数据来源 crawler 服务",
		Category:        "天气",
		SampleOutput:    "北京\n晴 26°C 东南风3级",
		TemplateSnippet: ".weather",
		ConfigFields: []ConfigField{
			{
				Key:     "city",
				Label:   "城市代码",
				Type:    "string",
				Default: "beijing",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		city := getString(config, "city", "beijing")
		return Weather(ctx, city), nil
	})

	// hotinfo — 今日热榜
	Register(ContentSource{
		Type:            "hotinfo",
		Name:            "今日热榜",
		Description:     "获取指定平台的今日热榜，数据来源 crawler 服务",
		Category:        "资讯",
		SampleOutput:    "[标题一](https://...)\n[标题二](https://...)",
		TemplateSnippet: ".hotinfo",
		ConfigFields: []ConfigField{
			{
				Key:     "typeId",
				Label:   "热榜类型",
				Type:    "string",
				Default: "weibo",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		typeId := getString(config, "typeId", "weibo")
		return HotInfo(ctx, typeId), nil
	})

	// zhishu — 股票指数
	Register(ContentSource{
		Type:            "zhishu",
		Name:            "股票指数",
		Description:     "获取沪深等股票指数实时行情，数据来源 crawler 服务",
		Category:        "财经",
		SampleOutput:    "上证指数 3200.00 +1.20%",
		TemplateSnippet: ".zhishu",
		ConfigFields: []ConfigField{
			{
				Key:     "codes",
				Label:   "指数代码（逗号分隔）",
				Type:    "string",
				Default: "sh000001",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return Zhishu(ctx, config), nil
	})

	// huilv — 汇率信息
	Register(ContentSource{
		Type:            "huilv",
		Name:            "汇率信息",
		Description:     "获取指定货币对人民币的汇率，数据来源 crawler 服务",
		Category:        "财经",
		SampleOutput:    "USD 买入: 7.23 卖出: 7.25",
		TemplateSnippet: ".huilv",
		ConfigFields: []ConfigField{
			{
				Key:     "currency",
				Label:   "货币代码",
				Type:    "string",
				Default: "USD",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return Huilv(ctx, config), nil
	})

	// jinjia — 金价信息
	Register(ContentSource{
		Type:            "jinjia",
		Name:            "金价信息",
		Description:     "获取黄金当前价格，数据来源 crawler 服务",
		Category:        "财经",
		SampleOutput:    "黄金 Au9999: 530.00元/克",
		TemplateSnippet: ".jinjia",
		ConfigFields: []ConfigField{
			{
				Key:     "code",
				Label:   "品种代码",
				Type:    "string",
				Default: "Au9999",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return Jinjia(ctx, config), nil
	})

	// yiyan — 每日一言
	Register(ContentSource{
		Type:            "yiyan",
		Name:            "每日一言",
		Description:     "获取随机一言，数据来源 moyu 服务",
		Category:        "生活",
		SampleOutput:    "生活不止眼前的苟且————「高晓松」",
		TemplateSnippet: ".yiyan",
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return Hitokoto(ctx), nil
	})

	// commemoration — 纪念日
	Register(ContentSource{
		Type:            "commemoration",
		Name:            "纪念日",
		Description:     "查询指定关键词对应的纪念日倒计时，数据来源 moyu 服务",
		Category:        "生活",
		SampleOutput:    "距离元旦还有 30 天",
		TemplateSnippet: ".commemoration",
		ConfigFields: []ConfigField{
			{
				Key:     "keyword",
				Label:   "纪念日关键词",
				Type:    "string",
				Default: "元旦",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		keyword := getString(config, "keyword", "元旦")
		return Commemoration(ctx, keyword), nil
	})

	// commemoration_remind — 纪念日提醒汇总
	Register(ContentSource{
		Type:            "commemoration_remind",
		Name:            "纪念日提醒汇总",
		Description:     "获取今日所有需要提醒的纪念日，返回格式化文本，数据来源 moyu 服务",
		Category:        "生活",
		SampleOutput:    "今天是「在一起」的第 365 天\n距离「旅行」还有 7 天",
		TemplateSnippet: ".commemoration_remind",
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return CommemorationRemind(ctx), nil
	})

	// commemoration_remind_subscribe — 纪念日微信订阅消息推送
	Register(ContentSource{
		Type:            "commemoration_remind_subscribe",
		Name:            "纪念日订阅消息推送",
		Description:     "向所有有纪念日的用户发送微信订阅消息提醒，调用 wechat 服务的订阅消息接口",
		Category:        "生活",
		SampleOutput:    "推送完成: 总计5条, 成功4条, 失败1条",
		TemplateSnippet: ".commemoration_remind_subscribe",
		ConfigFields: []ConfigField{
			{
				Key:     "templateId",
				Label:   "订阅消息模板ID",
				Type:    "string",
				Default: "",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		templateID := getString(config, "templateId", "")
		if templateID == "" {
			return "", pkg.NewBadRequest("templateId is required")
		}
		return CommemorationRemindSubscribe(ctx, templateID), nil
	})

	// limitCar — 限行信息
	Register(ContentSource{
		Type:            "limitCar",
		Name:            "限行信息",
		Description:     "获取指定城市今日车辆限行尾号，数据来源 crawler 服务",
		Category:        "生活",
		SampleOutput:    "🚗 限行尾号: 1和6",
		TemplateSnippet: ".limitCar",
		ConfigFields: []ConfigField{
			{
				Key:     "city",
				Label:   "城市",
				Type:    "string",
				Default: "北京",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		city := getString(config, "city", "北京")
		return LimitCar(ctx, city), nil
	})

	// list — 列表循环
	Register(ContentSource{
		Type:            "list",
		Name:            "列表循环",
		Description:     "按周期（day/weekly/monthly）依次输出列表中的内容",
		Category:        "自定义",
		SampleOutput:    "今日励志语句",
		TemplateSnippet: ".list",
		ConfigFields: []ConfigField{
			{
				Key:     "data",
				Label:   "列表内容（JSON 数组）",
				Type:    "string",
				Default: `["内容一","内容二"]`,
			},
			{
				Key:     "cycle",
				Label:   "切换周期",
				Type:    "select",
				Options: []string{"day", "weekly", "monthly"},
				Default: "day",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		key := getString(config, "key", "preview:list")
		cycle := getString(config, "cycle", "day")
		return List(ctx, config["data"], key, cycle), nil
	})

	// http — HTTP请求
	Register(ContentSource{
		Type:            "http",
		Name:            "HTTP请求",
		Description:     "发起自定义 HTTP 请求并返回响应结果",
		Category:        "自定义",
		SampleOutput:    `{"result":"..."}`,
		TemplateSnippet: ".http",
		ConfigFields: []ConfigField{
			{
				Key:     "url",
				Label:   "请求地址",
				Type:    "string",
				Default: "https://example.com/api",
			},
			{
				Key:     "http_method",
				Label:   "请求方法",
				Type:    "select",
				Options: []string{"GET", "POST"},
				Default: "GET",
			},
		},
	}, func(ctx context.Context, config map[string]interface{}) (string, error) {
		return Http(config), nil
	})
}
