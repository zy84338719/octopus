package templateutil

import (
	"encoding/json"
	"strings"
	"text/template"
	"time"
)

var SafeFuncMap = template.FuncMap{
	"toUpper":    strings.ToUpper,
	"toLower":    strings.ToLower,
	"trimSpace":  strings.TrimSpace,
	"replace":    strings.ReplaceAll,
	"contains":   strings.Contains,
	"hasPrefix":  strings.HasPrefix,
	"hasSuffix":  strings.HasSuffix,
	"now":        time.Now,
	"formatDate": func(layout string) string { return time.Now().Format(layout) },
	"add":        func(a, b int) int { return a + b },
	"sub":        func(a, b int) int { return a - b },
	"json": func(v interface{}) string {
		b, err := json.Marshal(v)
		if err != nil {
			return `""`
		}
		s := string(b)
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			return s[1 : len(s)-1]
		}
		return s
	},
}
