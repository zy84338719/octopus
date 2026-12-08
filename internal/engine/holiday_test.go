package engine

// HolidayChecker 冒烟：策略判定与空服务守卫（网络路径走 nnsutil，缓存契约
// 由 pkg/cache 上游 cachetest 契约套件保证——octopus 侧只剩薄胶水）。
import (
	"context"
	"testing"
)

func TestHolidayShouldSkipStrategies(t *testing.T) {
	h := NewHolidayChecker("", "") // serviceName 空：IsHoliday 恒 false（工作日口径）
	ctx := context.Background()

	cases := []struct {
		tactics string
		want    bool
	}{
		{"", false},
		{"不操作", false},
		{"只在工作日", false}, // 工作日不跳过
		{"只在假日", true},   // 工作日跳过
	}
	for _, c := range cases {
		if got := h.ShouldSkip(ctx, c.tactics); got != c.want {
			t.Fatalf("tactics=%q got=%v want=%v", c.tactics, got, c.want)
		}
	}
}

func TestHolidayEmptyServiceGuard(t *testing.T) {
	h := NewHolidayChecker("", "")
	if h.IsHoliday(context.Background()) {
		t.Fatal("空 serviceName 应恒返回 false（不触发回源）")
	}
}
