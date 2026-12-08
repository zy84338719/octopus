package webhook

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/expr-lang/expr"

	"github.com/oekit/pkg/encoding"
	"github.com/oekit/pkg/timex"

	"github.com/oekit/logx"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
)

var routingLog = logx.NewSlogLogger("octopus-routing")

// RuleContext 规则匹配上下文：结构化字段供 Match 用，Vars 供 Expr 条件求值（即模板变量）
type RuleContext struct {
	Source   string            // prometheus / grafana / zeus / agent
	Severity string            // 告警级别
	Status   string            // firing / resolved
	Agent    string            // agent 平台标识
	Event    string            // agent 事件
	Priority string            // info / normal / urgent（agent 显式指定或按事件默认映射）
	Labels   map[string]string // 匹配用标签（首条告警 labels+annotations / agent extra）
	Vars     map[string]string // 模板变量（表达式求值环境）
}

// ValidateExpr 保存期表达式校验：只做编译检查（语法/结构错误在保存时拦截，
// 不再静默「运行期永不命中」）。标识符留白（AllowUndefinedVariables）——
// 运行期求值按事件实际变量走（EvalBoolExpr 现场编译）；残余缺口：对字符串
// 取字段一类语义错误（如 `labels.env`）保存期发现不了，运行期仍按不命中记日志。
func ValidateExpr(src string) error {
	if strings.TrimSpace(src) == "" {
		return nil
	}
	if _, err := expr.Compile(src, expr.AllowUndefinedVariables(), expr.AsBool()); err != nil {
		return fmt.Errorf("invalid expr %q: %w", src, err)
	}
	return nil
}

// EvalBoolExpr 用 expr-lang/expr 对模板变量求值；表达式非法或求值出错按不命中处理并记日志
func EvalBoolExpr(src string, vars map[string]string) (bool, error) {
	if strings.TrimSpace(src) == "" {
		return true, nil
	}
	program, err := expr.Compile(src, expr.Env(vars), expr.AsBool())
	if err != nil {
		return false, fmt.Errorf("invalid expr %q: %w", src, err)
	}
	out, err := expr.Run(program, vars)
	if err != nil {
		return false, fmt.Errorf("eval expr %q failed: %w", src, err)
	}
	b, ok := out.(bool)
	if !ok {
		return false, fmt.Errorf("expr %q did not evaluate to bool", src)
	}
	return b, nil
}

// MatchRule 规则匹配：非空字段全部命中才算命中（AND）
func MatchRule(rule *models.RoutingRule, ctx *RuleContext) bool {
	m := &rule.Match
	if m.Source != "" && !strings.EqualFold(m.Source, ctx.Source) {
		return false
	}
	if len(m.Severity) > 0 && !containsFold(m.Severity, ctx.Severity) {
		return false
	}
	if m.Status != "" && !strings.EqualFold(m.Status, ctx.Status) {
		return false
	}
	if m.Agent != "" && !strings.EqualFold(m.Agent, ctx.Agent) {
		return false
	}
	if m.Event != "" && !strings.EqualFold(m.Event, ctx.Event) {
		return false
	}
	if m.Priority != "" && !strings.EqualFold(m.Priority, ctx.Priority) {
		return false
	}
	for k, want := range m.Labels {
		if ctx.Labels[k] != want {
			return false
		}
	}
	if m.Expr != "" {
		ok, err := EvalBoolExpr(m.Expr, ctx.Vars)
		if err != nil {
			routingLog.Warnf("[Routing] rule %q match expr error: %v", rule.Name, err)
			return false
		}
		if !ok {
			return false
		}
	}
	return true
}

// FirstMatchingRule 取第一条命中规则（声明顺序即优先级）
func FirstMatchingRule(rules []models.RoutingRule, ctx *RuleContext) *models.RoutingRule {
	for i := range rules {
		if MatchRule(&rules[i], ctx) {
			return &rules[i]
		}
	}
	return nil
}

// IsSilenced 规则静默判断：任一静默项命中且未过期即静默
func IsSilenced(rule *models.RoutingRule, ctx *RuleContext, now time.Time) bool {
	for _, s := range rule.Silence {
		if s.Until != "" {
			until, ok := timex.ParseFirst(s.Until, time.RFC3339)
			if !ok || now.After(until) {
				continue
			}
		}
		matched := len(s.Match) == 0 && s.Expr == ""
		for k, want := range s.Match {
			if ctx.Labels[k] == want {
				matched = true
				break
			}
		}
		if !matched && s.Expr != "" {
			if ok, err := EvalBoolExpr(s.Expr, ctx.Vars); err == nil && ok {
				matched = true
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// ApplyEnrich 变量增强：按映射表改写指定变量（值不在映射表内保持原值）
func ApplyEnrich(rule *models.RoutingRule, vars map[string]string) {
	for varName, mapping := range rule.Enrich {
		if v, ok := vars[varName]; ok {
			if mapped, ok2 := mapping[v]; ok2 {
				vars[varName] = mapped
			}
		}
	}
}

// DedupFingerprint 计算去重指纹：group_by 变量值按变量名排序拼接哈希；group_by 为空用 fallback
func DedupFingerprint(groupBy []string, vars map[string]string, fallback string) string {
	if len(groupBy) == 0 {
		return fallback
	}
	keys := append([]string(nil), groupBy...)
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+vars[k])
	}
	return encoding.Sha256(strings.Join(parts, "|"))[:32]
}

// ActionApplicable 动作级条件判断
func ActionApplicable(action *models.RuleAction, vars map[string]string) bool {
	if action.If == "" {
		return true
	}
	ok, err := EvalBoolExpr(action.If, vars)
	if err != nil {
		routingLog.Warnf("[Routing] action if expr error: %v", err)
		return false
	}
	return ok
}

// ResolveSubscribers 把动作里点名的订阅人（uid 列表）解析为通道集合（P3①）。
// 过滤规则：偏好启用、订阅来源包含本次来源（未配置来源 = 全部）、
// 免打扰窗口内跳过（urgent 无视免打扰）；解析结果与 directChannels 合并去重。
// 未知/被过滤的订阅人静默跳过（不阻断投递），查询失败记日志并回退直连通道。
func ResolveSubscribers(ctx context.Context, repo *repository.RepoContainer, subscriberUids []string, directChannels []uint,
	source, priority string, now time.Time) []uint {

	if len(subscriberUids) == 0 {
		return directChannels
	}
	prefs, err := repo.Subscriber.FindByUids(ctx, subscriberUids)
	if err != nil {
		routingLog.CtxWarnf(ctx, "[Routing] resolve subscribers failed: %v", err)
		return directChannels
	}

	merged := make([]uint, 0, len(directChannels)+8)
	seen := make(map[uint]bool)
	for _, id := range directChannels {
		if id != 0 && !seen[id] {
			seen[id] = true
			merged = append(merged, id)
		}
	}
	for _, pref := range prefs {
		if !pref.Enabled {
			continue
		}
		// 来源过滤：配置了订阅来源且不包含本次来源 → 跳过
		if sources := pref.Sources; len(sources) > 0 {
			hit := false
			for _, s := range sources {
				if strings.EqualFold(strings.TrimSpace(s), source) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		// 免打扰：窗口内跳过（urgent 直达）
		if priority != models.PriorityUrgent && pref.InQuietWindow(now) {
			continue
		}
		for _, id := range pref.Channels {
			if id != 0 && !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
	}
	return merged
}

func containsFold(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}
