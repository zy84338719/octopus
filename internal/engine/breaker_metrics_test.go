package engine

// 熔断弹性指标接线的语义锁定：状态迁移钩子（concurrency#351）恰一次记录
// 完整迁移矩阵；序列预写（metrics#138）让新通道首建即有 breaker_state=0。
// 测试对旧实现（样本后对比 from/to、NewMetrics 不预写）均先红后绿。
//
// 恢复矩阵用 NewBreaker 短冷却直建：生产缺省 cooldown=probeTimeout=1m
//（open→half-open 的触发条件），单测等不起；钩子与 channelSendBreaker
// 装配的是同一个 onChannelBreakerStateChange，接线正确性由触发面测试覆盖。

import (
	"context"
	"testing"
	"time"

	"github.com/oekit/concurrency/breaker"
	"github.com/oekit/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gatherOctopusMetric 在 oekit metrics.Registry 上按指标名+标签取样本值
// （gauge/counter 通用）；未找到 found=false。
func gatherOctopusMetric(t *testing.T, name string, labels map[string]string) (float64, bool) {
	t.Helper()
	families, err := metrics.Registry.Gather()
	require.NoError(t, err)
	for _, mf := range families {
		if mf.GetName() != name {
			continue
		}
		for _, m := range mf.GetMetric() {
			got := map[string]string{}
			for _, lp := range m.GetLabel() {
				got[lp.GetName()] = lp.GetValue()
			}
			match := true
			for k, v := range labels {
				if got[k] != v {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			if m.GetGauge() != nil {
				return m.GetGauge().GetValue(), true
			}
			if m.GetCounter() != nil {
				return m.GetCounter().GetValue(), true
			}
		}
	}
	return 0, false
}

// TestBreakerInitServicePreWritesState 熔断器首建即预写 breaker_state=0
// （metrics#138 InitService）：新通道还没投递过时序列已存在——「看板空白
// 无法区分没接入与正常关闭」的告警盲区关闭。修复前 NewMetrics 只注册
// collector、不预写任何序列，本断言恒 found=false。
func TestBreakerInitServicePreWritesState(t *testing.T) {
	const id = uint(99401)
	const typ = "breaker_fake_initsvc"

	// 只取熔断器（登记类型 + 预写序列），不发任何消息
	_ = channelSendBreaker(id, typ)

	v, ok := gatherOctopusMetric(t, "octopus_breaker_state", map[string]string{
		"service": typ,
		"kind":    "99401",
	})
	require.True(t, ok, "熔断器首建后 breaker_state 序列应已存在（InitService 预写）")
	assert.Equal(t, 0.0, v, "初始状态应为 closed(0)")
}

// TestBreakerTransitionHookTrip 触发面：sendGuarded 连续瞬时失败熔断，
// closed→open 由状态迁移钩子恰一次记录、gauge 同步为 open。
// （走 channelSendBreaker 完整装配：类型登记 + InitService + 钩子接线）
func TestBreakerTransitionHookTrip(t *testing.T) {
	const id = uint(99402)
	const typ = "breaker_fake_hook"

	adp := &funcAdapter{send: alwaysStatus(500)}
	ch := breakerChannel(id)
	ch.Type = typ
	ctx := context.Background()

	for range breakerTripConsecutive {
		_, err := sendGuarded(ctx, ch, adp, "m", "text")
		require.Error(t, err, "5xx 应报错")
	}

	v, ok := gatherOctopusMetric(t, "octopus_breaker_transitions_total", map[string]string{
		"service": typ, "kind": "99402", "from": "closed", "to": "open",
	})
	require.True(t, ok, "closed→open 迁移应被钩子记录")
	assert.Equal(t, 1.0, v, "closed→open 应恰一次（并发重记面由状态机锁内钩子关闭）")

	gv, ok := gatherOctopusMetric(t, "octopus_breaker_state", map[string]string{"service": typ, "kind": "99402"})
	require.True(t, ok)
	assert.Equal(t, 2.0, gv, "gauge 应为 open(2)")
}

// TestBreakerTransitionHookRecovery 恢复面矩阵：open→half_open（cooldown
// 期满放行真探测）与 half_open→closed（探测成功）必须各自成条。
//
// 红绿钉：旧「样本后对比 from/to」实现的 from 在 Allow 前取值——恢复路径
// 两跳被压成一条 open→closed（错记），本测试对旧实现必红。
func TestBreakerTransitionHookRecovery(t *testing.T) {
	const id = uint(99403)
	const typ = "breaker_fake_recover"

	// 类型登记 + 序列预写（等价 channelSendBreaker 首建，钩子反查标签用）
	breakerTypeRegistry.Store(id, typ)
	initBreakerSeries(typ, id)

	// 短冷却直建（生产缺省 cooldown=1m 单测等不起；钩子与生产装配同一个）
	b := breaker.NewBreaker("channel_send:99403",
		breaker.WithConsecutiveFailures(breakerTripConsecutive),
		breaker.WithCooldown(300*time.Millisecond),
		breaker.WithBreakerStateChangeHandler(onChannelBreakerStateChange),
	)
	ctx := context.Background()

	// 连续失败触发熔断
	for range breakerTripConsecutive {
		p, err := b.Allow(ctx)
		require.NoError(t, err)
		p.Fail()
	}
	v, ok := gatherOctopusMetric(t, "octopus_breaker_transitions_total", map[string]string{
		"service": typ, "kind": "99403", "from": "closed", "to": "open",
	})
	require.True(t, ok)
	assert.Equal(t, 1.0, v)

	// cooldown 期满 → 下一次 Allow 即真探测（open→half_open），成功 → 恢复
	time.Sleep(400 * time.Millisecond)
	p, err := b.Allow(ctx)
	require.NoError(t, err, "cooldown 期满应放行真探测")
	p.Pass()

	transLabels := func(from, to string) map[string]string {
		return map[string]string{"service": typ, "kind": "99403", "from": from, "to": to}
	}
	v, ok = gatherOctopusMetric(t, "octopus_breaker_transitions_total", transLabels("open", "half_open"))
	require.True(t, ok, "open→half_open（cooldown 期满探测放行）应被钩子单独记录")
	assert.Equal(t, 1.0, v)

	v, ok = gatherOctopusMetric(t, "octopus_breaker_transitions_total", transLabels("half_open", "closed"))
	require.True(t, ok, "half_open→closed（探测成功）应被钩子单独记录")
	assert.Equal(t, 1.0, v)

	_, hasBad := gatherOctopusMetric(t, "octopus_breaker_transitions_total", transLabels("open", "closed"))
	assert.False(t, hasBad, "open→closed 直连不应存在——恢复必须经 half_open 两跳（旧样本对比实现的错记形态）")

	gv, ok := gatherOctopusMetric(t, "octopus_breaker_state", map[string]string{"service": typ, "kind": "99403"})
	require.True(t, ok)
	assert.Equal(t, 0.0, gv, "恢复后 gauge 应回到 closed(0)")
}
