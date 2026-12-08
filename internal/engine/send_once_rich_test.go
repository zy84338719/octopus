package engine

import (
	"context"
	"testing"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"

	"github.com/stretchr/testify/assert"
)

// richFakeAdapter 可录制的假适配器：可选携带卡片构建能力
type richFakeAdapter struct {
	adapter.ChannelAdapter
	card *richFakeCardBuilder
	// 最后一次收到的实参
	lastContent string
	lastMsgType string
}

func (f *richFakeAdapter) Type() string { return "rich_fake" }
func (f *richFakeAdapter) ValidateConfig(map[string]interface{}) error {
	return nil
}
func (f *richFakeAdapter) Send(ctx context.Context, ch adapter.ChannelView, content, msgType string) (*adapter.ChannelSendResult, error) {
	f.lastContent, f.lastMsgType = content, msgType
	return &adapter.ChannelSendResult{StatusCode: 200}, nil
}

type richFakeCardBuilder struct{}

func (b *richFakeCardBuilder) CardMsgType() string { return "interactive" }
func (b *richFakeCardBuilder) BuildCard(content string) (string, bool) {
	if content == "unbuildable" {
		return "", false
	}
	return `{"elements":[]}`, true
}

// card 非 nil 时 richFakeAdapter 隐式满足 engine.CardBuilder（委托实现）
func (f *richFakeAdapter) CardMsgType() string { return f.card.CardMsgType() }
func (f *richFakeAdapter) BuildCard(c string) (string, bool) {
	if f.card == nil {
		return "", false
	}
	return f.card.BuildCard(c)
}

func richFixture(adp adapter.ChannelAdapter) (*models.Channel, func()) {
	adapter.RegisterChannelAdapter(adp.Type(), adp)
	ch := &models.Channel{Name: "rich-test", Type: adp.Type(), Config: "{}"}
	ch.ID = 99001
	ResetChannelLimiters()
	return ch, func() { ResetChannelLimiters() }
}

func TestSendOnceCardUpgrade(t *testing.T) {
	adp := &richFakeAdapter{card: &richFakeCardBuilder{}}
	ch, cleanup := richFixture(adp)
	defer cleanup()

	_, err := sendOnce(context.Background(), adp, ch, "# hi", MsgTypeCard)
	assert.Nil(t, err)
	assert.Equal(t, `{"elements":[]}`, adp.lastContent, "有卡片能力 → 升级为原生卡片 JSON")
	assert.Equal(t, "interactive", adp.lastMsgType)
}

func TestSendOnceCardFallbackNoBuilder(t *testing.T) {
	adp := &richFakeAdapter{} // 无 CardBuilder 能力
	ch, cleanup := richFixture(adp)
	defer cleanup()

	_, err := sendOnce(context.Background(), adp, ch, "# hi", MsgTypeCard)
	assert.Nil(t, err)
	assert.Equal(t, "# hi", adp.lastContent, "无卡片能力 → 内容原样保留")
	assert.Equal(t, "markdown", adp.lastMsgType, "回退 markdown")
}

func TestSendOnceCardFallbackUnbuildable(t *testing.T) {
	adp := &richFakeAdapter{card: &richFakeCardBuilder{}}
	ch, cleanup := richFixture(adp)
	defer cleanup()

	_, err := sendOnce(context.Background(), adp, ch, "unbuildable", MsgTypeCard)
	assert.Nil(t, err)
	assert.Equal(t, "unbuildable", adp.lastContent, "构建失败 → 内容原样保留")
	assert.Equal(t, "markdown", adp.lastMsgType)
}

func TestSendOnceOtherMsgTypeUntouched(t *testing.T) {
	adp := &richFakeAdapter{card: &richFakeCardBuilder{}}
	ch, cleanup := richFixture(adp)
	defer cleanup()

	_, err := sendOnce(context.Background(), adp, ch, "plain", "text")
	assert.Nil(t, err)
	assert.Equal(t, "plain", adp.lastContent)
	assert.Equal(t, "text", adp.lastMsgType, "非 card 类型不触发升级")
}
