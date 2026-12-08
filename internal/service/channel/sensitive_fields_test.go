package channel

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// TestSensitiveFieldsRegisteredForAllTypes 安全绊线：登记表（ValidChannelTypes）里的每个
// 通道类型都必须在 channelcfg.GetSensitiveFields 显式登记敏感字段，或属于刻意明文的
// 入向接入类型。新增通道类型忘了登记时（AGENTS.md 安全基线要求），本测试会红。
func TestSensitiveFieldsRegisteredForAllTypes(t *testing.T) {
	cfg := &channelcfg.ChannelConfig{}
	for channelType := range ValidChannelTypes {
		fields := cfg.GetSensitiveFields(channelType)
		if isIngestChannelType(channelType) {
			assert.Nil(t, fields, "入向类型 %s 的 token 设计上明文，不应登记加密字段", channelType)
			continue
		}
		assert.NotNil(t, fields, "通道类型 %s 未登记敏感字段（channelcfg.GetSensitiveFields），"+
			"凭据将明文落库——如该类型确无敏感字段，请在此测试显式豁免", channelType)
		assert.NotEmpty(t, fields, "通道类型 %s 敏感字段登记为空列表", channelType)
	}
}
