package channel

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestReferencedChannelsScope 接入通道的目标/降级/路由动作通道与模板引用
// 必须落在创建者 scope 内（普通用户不能向他人通道投递或引用他人模板）。
func TestReferencedChannelsScope(t *testing.T) {
	db, _ := testdb.Setup(t)
	svc := NewChannelService()
	ctx := context.Background()

	own := &models.Channel{Name: "own", Type: "webhook", Status: 1, Config: "{}", Uid: "user-a"}
	other := &models.Channel{Name: "other", Type: "webhook", Status: 1, Config: "{}", Uid: "user-b"}
	assert.Nil(t, db.Create(own).Error)
	assert.Nil(t, db.Create(other).Error)

	ownTarget := map[string]interface{}{"target_channel_ids": []interface{}{float64(own.ID)}}
	assert.Nil(t, svc.validateTargetChannels(ctx, ownTarget, "user-a", "user"))
	assert.NotNil(t, svc.validateTargetChannels(ctx, ownTarget, "user-b", "user"))
	assert.Nil(t, svc.validateTargetChannels(ctx, ownTarget, "user-b", "admin"))

	otherFallback := map[string]interface{}{"fallback_channel_ids": []interface{}{float64(other.ID)}}
	assert.NotNil(t, svc.validateReferencedChannels(ctx, otherFallback, "user-a", "user"))
	assert.Nil(t, svc.validateReferencedChannels(ctx, otherFallback, "user-a", "admin"))

	// 路由动作通道同样受 scope 约束
	otherAction := map[string]interface{}{
		"routing_rules": []interface{}{map[string]interface{}{
			"actions": []interface{}{map[string]interface{}{"channels": []interface{}{float64(other.ID)}}},
		}},
	}
	assert.NotNil(t, svc.validateReferencedChannels(ctx, otherAction, "user-a", "user"))

	// 他人模板不能被挂到自己的接入通道
	otherTmpl := &models.MsgTemplate{Name: "t", TemplateContent: "hi", Uid: "user-b"}
	assert.Nil(t, db.Create(otherTmpl).Error)
	otherTemplate := map[string]interface{}{"msg_template_id": float64(otherTmpl.ID)}
	assert.NotNil(t, svc.validateReferencedChannels(ctx, otherTemplate, "user-a", "user"))
	assert.Nil(t, svc.validateReferencedChannels(ctx, otherTemplate, "user-a", "admin"))
}
