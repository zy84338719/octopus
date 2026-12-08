package adapter

import (
	"strings"
)

// 富格式渲染（P3⑤ 同源多格式）：模板仍只写一份 markdown，发送时经 ParseRichDoc
// 解析为中间表示（标题/字段/正文/按钮），由实现 CardBuilder 的适配器升级为平台原生卡片
// （飞书 interactive 等）；无富格式能力的通道回退 markdown，行为不回退不丢内容。
//
// markdown 约定子集（逐行解析）：
//
//	# 标题            → 卡片标题（首个非空行）
//	- 键: 值           → 字段（两列展示）
//	[按钮文字](URL)    → 动作按钮（独立成行，最多 3 个）
//	其余行             → 正文（markdown 透传）
//
// 约定之外的 markdown 原样保留在正文，不会丢内容。

// RichButton 动作按钮
type RichButton struct {
	Text string
	URL  string
}

// RichDoc 富格式中间表示
type RichDoc struct {
	Title   string
	Fields  [][2]string
	Body    []string
	Buttons []RichButton
}

// ParseRichDoc 把渲染后的 markdown 解析为富格式中间表示（纯函数，无平台语义）
func ParseRichDoc(markdown string) RichDoc {
	doc := RichDoc{}
	lines := strings.Split(strings.TrimRight(markdown, "\n"), "\n")
	titleTaken := false
	for _, line := range lines {
		line = strings.TrimRight(line, " \t\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// 首个非空行是 "# 标题" → 卡片标题
		if !titleTaken {
			titleTaken = true
			if strings.HasPrefix(trimmed, "# ") {
				doc.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
				continue
			}
		}
		// 字段：- key: value / - **key**: value / **key**: value
		if k, v, ok := parseFieldLine(trimmed); ok {
			doc.Fields = append(doc.Fields, [2]string{k, v})
			continue
		}
		// 按钮：[text](url) 独立成行（最多 3 个）
		if text, url, ok := parseButtonLine(trimmed); ok && len(doc.Buttons) < 3 {
			doc.Buttons = append(doc.Buttons, RichButton{Text: text, URL: url})
			continue
		}
		doc.Body = append(doc.Body, line)
	}
	return doc
}

// IsEmpty 内容全为空（无任何可渲染结构），调用方可直接回退
func (d RichDoc) IsEmpty() bool {
	return d.Title == "" && len(d.Fields) == 0 && len(d.Body) == 0 && len(d.Buttons) == 0
}

// parseFieldLine 识别字段行：`- key: value`、`- **key**: value`、`**key**: value`
func parseFieldLine(line string) (key, value string, ok bool) {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "- ")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "**") {
		end := strings.Index(s[2:], "**")
		if end < 0 {
			return "", "", false
		}
		key = s[2 : 2+end]
		rest := strings.TrimSpace(s[2+end+2:])
		if !strings.HasPrefix(rest, ":") {
			return "", "", false
		}
		return key, strings.TrimSpace(rest[1:]), key != "" && strings.TrimSpace(rest[1:]) != ""
	}
	idx := strings.Index(s, ": ")
	if idx <= 0 {
		return "", "", false
	}
	key, value = s[:idx], strings.TrimSpace(s[idx+2:])
	if strings.ContainsAny(key, "*[]()") { // 含 markdown 语法的不算纯字段键
		return "", "", false
	}
	return key, value, key != "" && value != ""
}

// parseButtonLine 识别整行链接按钮：`[text](url)`
func parseButtonLine(line string) (text, url string, ok bool) {
	if !strings.HasPrefix(line, "[") {
		return "", "", false
	}
	end := strings.Index(line, "](")
	if end < 0 || !strings.HasSuffix(line, ")") {
		return "", "", false
	}
	text = line[1:end]
	url = line[end+2 : len(line)-1]
	if text == "" || url == "" || strings.Contains(text, "]") {
		return "", "", false
	}
	return text, url, true
}
