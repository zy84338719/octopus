package channel

import (
	"encoding/json"
	"testing"

	"github.com/zy84338719/octopus/internal/models"
)

func mustRules(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("bad fixture json: %v", err)
	}
	return m
}

func TestValidateRoutingRules(t *testing.T) {
	cases := []struct {
		name    string
		config  string
		wantErr bool
	}{
		{
			name:   "无规则字段放行",
			config: `{"token":"t","target_channel_ids":[1]}`,
		},
		{
			name:   "合法规则",
			config: `{"routing_rules":[{"name":"prod","match":{"severity":["critical"]},"actions":[{"channels":[2]}],"dedup":{"group_by":["alertname"],"window_seconds":300},"escalate":{"after_minutes":30,"channels":[3],"max_repeats":2}}]}`,
		},
		{
			name:   "订阅人动作合法",
			config: `{"routing_rules":[{"actions":[{"subscribers":["u1"]}]}]}`,
		},
		{
			name:   "表达式合法",
			config: `{"routing_rules":[{"match":{"expr":"severity == \"critical\" && env != \"test\""},"actions":[{"channels":[1],"if":"suppressedCount > 0"}],"silence":[{"expr":"alertname matches \"Planned\""}]}]}`,
		},
		{
			name:    "match 表达式语法错误",
			config:  `{"routing_rules":[{"match":{"expr":"severity =="},"actions":[{"channels":[1]}]}]}`,
			wantErr: true,
		},
		{
			name:    "动作条件表达式语法错误",
			config:  `{"routing_rules":[{"actions":[{"channels":[1],"if":"severity ==="}]}]}`,
			wantErr: true,
		},
		{
			name:    "静默表达式语法错误",
			config:  `{"routing_rules":[{"actions":[{"channels":[1]}],"silence":[{"expr":"(a"}]}]}`,
			wantErr: true,
		},
		{
			name:    "动作缺失",
			config:  `{"routing_rules":[{"name":"no-actions","match":{}}]}`,
			wantErr: true,
		},
		{
			name:    "动作无目标",
			config:  `{"routing_rules":[{"actions":[{"if":` + `"severity == \"critical\""` + `}]}]}`,
			wantErr: true,
		},
		{
			name:    "去重窗口为 0",
			config:  `{"routing_rules":[{"actions":[{"channels":[1]}],"dedup":{"window_seconds":0}}]}`,
			wantErr: true,
		},
		{
			name:    "升级缺通道",
			config:  `{"routing_rules":[{"actions":[{"channels":[1]}],"escalate":{"after_minutes":30}}]}`,
			wantErr: true,
		},
		{
			name:    "升级分钟为 0",
			config:  `{"routing_rules":[{"actions":[{"channels":[1]}],"escalate":{"after_minutes":0,"channels":[2]}}]}`,
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateRoutingRules(mustRules(t, tc.config))
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateRoutingRules err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

// 编译期守护：校验目标是 models.RoutingRule 的真实结构，防止字段漂移后校验失真
var _ = models.RoutingRule{}
