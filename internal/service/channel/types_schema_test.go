package channel

import (
	"encoding/json"
	"testing"
)

// TestValidChannelTypeSchemasAreJSON 锁定前端动态表单契约：每个登记类型返回的
// ConfigSchema 必须能被 json.Unmarshal 解析（新增通道类型时防止手写 schema 漂移）。
func TestValidChannelTypeSchemasAreJSON(t *testing.T) {
	for typ := range ValidChannelTypes {
		schema := getTypeConfigSchema(typ)
		var v map[string]interface{}
		if err := json.Unmarshal([]byte(schema), &v); err != nil {
			t.Errorf("%s: invalid config schema: %v", typ, err)
		}
	}
}
