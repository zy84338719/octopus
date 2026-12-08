package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"text/template"

	"github.com/zy84338719/octopus/pkg"
	"github.com/zy84338719/octopus/pkg/templateutil"
)

var varKeyRe = regexp.MustCompile(`\{\{\s*\.(\w+)`)

// TemplateRenderer 模板渲染器 — 负责将 Go Template + Variables 渲染为消息内容
type TemplateRenderer struct{}

// Render 渲染模板内容
// templateContent: Go text/template 字符串
// variables: 变量值 map {"key": "value"}
func (r *TemplateRenderer) Render(templateContent string, variables map[string]string) (string, error) {
	tmpl, err := template.New("msg").
		Funcs(templateutil.SafeFuncMap).
		Option("missingkey=default").
		Parse(templateContent)
	if err != nil {
		return "", fmt.Errorf("parse template failed: %w", err)
	}

	// 填充通用默认值，避免 <no value>
	data := make(map[string]string, len(variables)+20)
	commonKeys := []string{
		"content", "title", "level", "message", "time", "hostname",
		"service_name", "env", "status", "count", "link", "url",
		"picurl", "image_base64", "image_md5", "description",
	}
	for _, k := range commonKeys {
		data[k] = ""
	}
	for k, v := range variables {
		data[k] = v
	}

	for _, m := range varKeyRe.FindAllStringSubmatch(templateContent, -1) {
		if len(m) > 1 {
			if _, ok := data[m[1]]; !ok {
				data[m[1]] = ""
			}
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template failed: %w", err)
	}
	return buf.String(), nil
}

// ValidateVariablesDef 校验模板变量定义的语法（写入侧调用，防非法定义入库后发送侧才炸）。
// 空定义合法（模板可不声明变量）；非空必须是 JSON 数组 [{name,type,required,default},...]，
// 且每项 name 非空。
func ValidateVariablesDef(variablesDef string) error {
	if strings.TrimSpace(variablesDef) == "" {
		return nil
	}
	var defs []VariableDef
	if err := json.Unmarshal([]byte(variablesDef), &defs); err != nil {
		return pkg.NewBadRequest("variables 必须是 JSON 数组（[{\"name\":\"title\",...}]）: " + err.Error())
	}
	for i, def := range defs {
		if strings.TrimSpace(def.Name) == "" {
			return pkg.NewBadRequest(fmt.Sprintf("variables[%d].name 不能为空", i))
		}
	}
	return nil
}

// Validate 校验模板变量是否满足必填要求
// variablesDef: JSON 字符串 [{"name":"title","type":"string","required":true,...}]
// providedVars: 调用方提供的变量值
func (r *TemplateRenderer) Validate(variablesDef string, providedVars map[string]string) error {
	if variablesDef == "" {
		return nil
	}

	var defs []VariableDef
	if err := json.Unmarshal([]byte(variablesDef), &defs); err != nil {
		return pkg.NewBadRequest("parse variables definition failed: " + err.Error())
	}

	for _, def := range defs {
		if def.Required {
			val, ok := providedVars[def.Name]
			if !ok || strings.TrimSpace(val) == "" {
				if def.Default == "" {
					return pkg.NewBadRequest(fmt.Sprintf("required variable '%s' is missing", def.Name))
				}
			}
		}
	}
	return nil
}

// ApplyDefaults returns a new map with defaults applied without modifying the original.
func (r *TemplateRenderer) ApplyDefaults(variablesDef string, providedVars map[string]string) map[string]string {
	result := make(map[string]string, len(providedVars))
	for k, v := range providedVars {
		result[k] = v
	}

	if variablesDef == "" {
		return result
	}

	var defs []VariableDef
	if err := json.Unmarshal([]byte(variablesDef), &defs); err != nil {
		return result
	}

	for _, def := range defs {
		if _, ok := result[def.Name]; !ok && def.Default != "" {
			result[def.Name] = def.Default
		}
	}
	return result
}

// VariableDef 变量定义结构
type VariableDef struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

// NewTemplateRenderer 创建模板渲染器
func NewTemplateRenderer() *TemplateRenderer {
	return &TemplateRenderer{}
}
