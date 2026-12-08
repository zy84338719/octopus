package models

// 免打扰窗口判定纯逻辑测试：跨午夜窗口是边界高发区，表驱动锁死语义
// （窗口 [start, end) 含头不含尾；跨午夜为 [start,1440)∪[0,end)）。

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func quiet(start, end *int) *Subscriber {
	return &Subscriber{QuietStartMin: start, QuietEndMin: end}
}

func ip(v int) *int { return &v }

func at(hour, min int) time.Time {
	return time.Date(2026, 10, 3, hour, min, 0, 0, time.Local)
}

func TestInQuietWindow(t *testing.T) {
	cases := []struct {
		name   string
		sub    *Subscriber
		at     time.Time
		expect bool
	}{
		{"未配置窗口", quiet(nil, nil), at(23, 0), false},
		{"只配了开始", quiet(ip(1320), nil), at(23, 0), false},
		{"只配了结束", quiet(nil, ip(420)), at(23, 0), false},
		{"start==end 视为未启用", quiet(ip(600), ip(600)), at(10, 0), false},
		{"越界值视为未启用", quiet(ip(-1), ip(600)), at(10, 0), false},
		{"越界值视为未启用2", quiet(ip(600), ip(1440)), at(10, 0), false},

		// 同日窗口 09:00-18:00
		{"同日窗口_起边界含", quiet(ip(540), ip(1080)), at(9, 0), true},
		{"同日窗口_内", quiet(ip(540), ip(1080)), at(12, 30), true},
		{"同日窗口_终边界不含", quiet(ip(540), ip(1080)), at(18, 0), false},
		{"同日窗口_窗外", quiet(ip(540), ip(1080)), at(8, 59), false},

		// 跨午夜窗口 22:00(1320)-07:00(420)
		{"跨午夜_起边界含", quiet(ip(1320), ip(420)), at(22, 0), true},
		{"跨午夜_深夜", quiet(ip(1320), ip(420)), at(23, 59), true},
		{"跨午夜_午夜零点", quiet(ip(1320), ip(420)), at(0, 0), true},
		{"跨午夜_清晨", quiet(ip(1320), ip(420)), at(6, 59), true},
		{"跨午夜_终边界不含", quiet(ip(1320), ip(420)), at(7, 0), false},
		{"跨午夜_白天", quiet(ip(1320), ip(420)), at(12, 0), false},
		{"跨午夜_起前一刻", quiet(ip(1320), ip(420)), at(21, 59), false},
	}
	for _, c := range cases {
		assert.Equal(t, c.expect, c.sub.InQuietWindow(c.at), c.name)
	}
}

func TestFormatQuiet(t *testing.T) {
	assert.Equal(t, "22:00-07:00", quiet(ip(1320), ip(420)).FormatQuiet())
	assert.Equal(t, "09:05-18:30", quiet(ip(545), ip(1110)).FormatQuiet())
	assert.Equal(t, "", quiet(nil, nil).FormatQuiet())
}
