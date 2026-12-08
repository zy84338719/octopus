package validator

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ValidateJSON 校验字符串是否为合法 JSON
func ValidateJSON(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil // 空字符串允许通过
	}

	var v interface{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return fmt.Errorf("JSON 格式非法: %w", err)
	}
	return nil
}

// ValidateTaskName 校验任务名称（非空，长度 1-128）
func ValidateTaskName(name string) error {
	return validateName(name, "任务名称")
}

// validateName 通用名称校验
func validateName(name, label string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("%s不能为空", label)
	}
	if len(trimmed) > 128 {
		return fmt.Errorf("%s长度不能超过 128 个字符，当前 %d 个字符", label, len(trimmed))
	}
	return nil
}
