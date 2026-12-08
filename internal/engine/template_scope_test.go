package engine

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/testdb"
)

// TestResolveSendContentTemplateScope 模板渲染按调用者 scope：跨租户 templateId
// 不能被渲染后投递到自己的通道；内置模板对所有用户可读。
func TestResolveSendContentTemplateScope(t *testing.T) {
	db, _ := testdb.Setup(t)
	repo := repository.Default
	dispatcher := NewChannelDispatcher(repo)
	ctx := context.Background()

	other := &models.MsgTemplate{
		Name: "other", TemplateContent: "secret {{.v}}", Variables: "[]", Uid: "user-b",
	}
	assert.Nil(t, db.Create(other).Error)

	req := &SendRequest{
		TemplateId: other.ID, Uid: "user-a", Role: "user",
		Variables: map[string]string{"v": "x"},
	}
	if _, _, err := dispatcher.resolveSendContent(ctx, repo, req); err == nil {
		t.Fatal("cross-tenant template should be rejected")
	}

	// admin 可读他人模板
	req.Role = "admin"
	if _, _, err := dispatcher.resolveSendContent(ctx, repo, req); err != nil {
		t.Fatalf("admin should read any template: %v", err)
	}

	// 内置模板对所有用户可读
	builtin := &models.MsgTemplate{
		Name: "builtin", TemplateContent: "hello {{.v}}", Variables: "[]", IsDefault: true, Uid: "user-b",
	}
	assert.Nil(t, db.Create(builtin).Error)
	req.TemplateId, req.Uid, req.Role = builtin.ID, "user-a", "user"
	if _, _, err := dispatcher.resolveSendContent(ctx, repo, req); err != nil {
		t.Fatalf("builtin template should be readable: %v", err)
	}
}
