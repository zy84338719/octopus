package webhook

// 路由规则纯函数表驱动单测：match 组合、expr 边界、静默过期、指纹稳定性、变量增强。

import (
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
)

func baseCtx() *RuleContext {
	return &RuleContext{
		Source:   "prometheus",
		Severity: "critical",
		Status:   "firing",
		Priority: "normal",
		Labels:   map[string]string{"env": "prod", "alertname": "HighCPU"},
		Vars:     map[string]string{"severity": "critical", "env": "prod", "instance": "node-1"},
	}
}

func TestMatchRule(t *testing.T) {
	cases := []struct {
		name  string
		match models.RuleMatch
		ctx   *RuleContext
		want  bool
	}{
		{"空匹配恒真", models.RuleMatch{}, baseCtx(), true},
		{"severity 命中（大小写不敏感）", models.RuleMatch{Severity: []string{"CRITICAL"}}, baseCtx(), true},
		{"severity 不命中", models.RuleMatch{Severity: []string{"warning"}}, baseCtx(), false},
		{"labels 子集命中", models.RuleMatch{Labels: map[string]string{"env": "prod"}}, baseCtx(), true},
		{"labels 值不匹配", models.RuleMatch{Labels: map[string]string{"env": "staging"}}, baseCtx(), false},
		{"labels 键不存在", models.RuleMatch{Labels: map[string]string{"region": "cn"}}, baseCtx(), false},
		{"source 不匹配", models.RuleMatch{Source: "agent"}, baseCtx(), false},
		{"status 不匹配", models.RuleMatch{Status: "resolved"}, baseCtx(), false},
		{"priority 命中", models.RuleMatch{Priority: "normal"}, baseCtx(), true},
		{"AND 组合全中", models.RuleMatch{Source: "prometheus", Severity: []string{"critical"}, Labels: map[string]string{"env": "prod"}}, baseCtx(), true},
		{"AND 组合一票否决", models.RuleMatch{Source: "prometheus", Severity: []string{"warning"}}, baseCtx(), false},
		{"expr 命中", models.RuleMatch{Expr: `env == "prod" && severity == "critical"`}, baseCtx(), true},
		{"expr 不命中", models.RuleMatch{Expr: `env == "staging"`}, baseCtx(), false},
	}
	for _, c := range cases {
		rule := &models.RoutingRule{Name: c.name, Match: c.match}
		assert.DeepEqual(t, c.want, MatchRule(rule, c.ctx))
	}
}

func TestEvalBoolExpr(t *testing.T) {
	vars := map[string]string{"severity": "critical", "count": "3"}

	// 空表达式恒真
	ok, err := EvalBoolExpr("", vars)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	// 比较与逻辑组合
	ok, err = EvalBoolExpr(`severity == "critical" && count != "0"`, vars)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	// 字符串包含（expr 的 matches 语法）
	ok, err = EvalBoolExpr(`severity matches "crit"`, vars)
	assert.Nil(t, err)
	assert.DeepEqual(t, true, ok)

	// 非法表达式报错
	_, err = EvalBoolExpr(`severity ==== "x"`, vars)
	assert.NotNil(t, err)

	// 非 bool 求值结果报错
	_, err = EvalBoolExpr(`count + 1`, vars)
	assert.NotNil(t, err)

	// 不存在的变量报错（防拼写错误静默放行）
	_, err = EvalBoolExpr(`servrity == "critical"`, vars)
	assert.NotNil(t, err)
}

// TestValidateExpr 保存期编译校验：语法错误拦截、标识符留白（事件变量保存期未知）、
// 非 bool 形态拦截、空表达式放行。
func TestValidateExpr(t *testing.T) {
	assert.Nil(t, ValidateExpr(""))
	assert.Nil(t, ValidateExpr(`severity == "critical" && env != "test"`))
	assert.Nil(t, ValidateExpr(`unknownVar matches "x"`)) // 未定义标识符保存期放行
	assert.NotNil(t, ValidateExpr(`severity ==`))         // 语法错误必须拦截
	assert.NotNil(t, ValidateExpr(`(a`))                  // 括号不闭合必须拦截
	assert.NotNil(t, ValidateExpr(`1 + 1`))               // 非 bool 形态必须拦截
}

func TestIsSilenced(t *testing.T) {
	now := time.Now()
	ctx := baseCtx()

	// 未配置静默
	rule := &models.RoutingRule{}
	assert.DeepEqual(t, false, IsSilenced(rule, ctx, now))

	// 标签命中即静默
	rule.Silence = []models.RuleSilence{{Match: map[string]string{"alertname": "HighCPU"}}}
	assert.DeepEqual(t, true, IsSilenced(rule, ctx, now))

	// until 过期后不再静默
	rule.Silence = []models.RuleSilence{{
		Match: map[string]string{"alertname": "HighCPU"},
		Until: now.Add(-time.Minute).Format(time.RFC3339),
	}}
	assert.DeepEqual(t, false, IsSilenced(rule, ctx, now))

	// until 未过期仍静默
	rule.Silence = []models.RuleSilence{{
		Match: map[string]string{"alertname": "HighCPU"},
		Until: now.Add(time.Minute).Format(time.RFC3339),
	}}
	assert.DeepEqual(t, true, IsSilenced(rule, ctx, now))

	// 非法 until 跳过该条（fail-open：配置错误不吞告警）
	rule.Silence = []models.RuleSilence{{
		Match: map[string]string{"alertname": "HighCPU"},
		Until: "not-a-time",
	}}
	assert.DeepEqual(t, false, IsSilenced(rule, ctx, now))

	// expr 静默
	rule.Silence = []models.RuleSilence{{Expr: `instance == "node-1"`}}
	assert.DeepEqual(t, true, IsSilenced(rule, ctx, now))
}

func TestDedupFingerprint(t *testing.T) {
	vars := map[string]string{"alertname": "HighCPU", "instance": "node-1", "env": "prod"}

	// group_by 顺序无关（内部排序）
	fp1 := DedupFingerprint([]string{"alertname", "instance"}, vars, "fb")
	fp2 := DedupFingerprint([]string{"instance", "alertname"}, vars, "fb")
	assert.DeepEqual(t, fp1, fp2)

	// 不同 group_by 值 → 不同指纹
	vars2 := map[string]string{"alertname": "HighCPU", "instance": "node-2"}
	assert.NotEqual(t, fp1, DedupFingerprint([]string{"alertname", "instance"}, vars2, "fb"))

	// 空 group_by → fallback 原样返回
	assert.DeepEqual(t, "fb", DedupFingerprint(nil, vars, "fb"))

	// 缺失变量按空串参与（同一 context 稳定）
	fp3 := DedupFingerprint([]string{"alertname", "missing"}, vars, "fb")
	assert.DeepEqual(t, fp3, DedupFingerprint([]string{"alertname", "missing"}, vars, "fb"))
}

func TestApplyEnrich(t *testing.T) {
	vars := map[string]string{"env": "cn-north", "region": "gb"}
	rule := &models.RoutingRule{
		Enrich: map[string]map[string]string{
			"env:": nil, // 占位，下方重赋
		},
	}
	rule.Enrich = map[string]map[string]string{
		"env":    {"cn-north": "北京机房"},
		"region": {"cn-north": "不会命中（region 值是 gb）"},
		"absent": {"x": "y"},
	}
	ApplyEnrich(rule, vars)
	assert.DeepEqual(t, "北京机房", vars["env"])
	assert.DeepEqual(t, "gb", vars["region"])
}

func TestActionApplicable(t *testing.T) {
	vars := map[string]string{"severity": "critical"}

	// 无条件恒真
	assert.DeepEqual(t, true, ActionApplicable(&models.RuleAction{}, vars))
	// 条件命中
	assert.DeepEqual(t, true, ActionApplicable(&models.RuleAction{If: `severity == "critical"`}, vars))
	// 条件不命中
	assert.DeepEqual(t, false, ActionApplicable(&models.RuleAction{If: `severity == "warning"`}, vars))
	// 非法条件按不命中处理（fail-closed）
	assert.DeepEqual(t, false, ActionApplicable(&models.RuleAction{If: `severity >>> "x"`}, vars))
}
