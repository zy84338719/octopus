package subscriber

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/test/assert"

	submodel "github.com/zy84338719/octopus/biz/model/octopus_subscriber"
	"github.com/zy84338719/octopus/internal/testdb"
	"github.com/zy84338719/octopus/pkg"
)

// TestCreateRequiresSelfScope 创建口 scope 校验：非 admin 只能为自己创建，
// 替他人写入订阅偏好必须 403（Update/Delete 已有同类校验，Create 此前漏配）。
func TestCreateRequiresSelfScope(t *testing.T) {
	_, _ = testdb.Setup(t)
	svc := NewSubscriberService()
	ctx := context.Background()

	err := svc.Create(ctx, &submodel.SubscriberCreateReq{UID: "victim"}, "attacker", "user")
	var appErr *pkg.AppError
	if !errors.As(err, &appErr) || appErr.HTTPCode != 403 {
		t.Fatalf("cross-user create should be forbidden, got %v", err)
	}

	assert.Nil(t, svc.Create(ctx, &submodel.SubscriberCreateReq{UID: "alice"}, "alice", "user"))
	assert.Nil(t, svc.Create(ctx, &submodel.SubscriberCreateReq{UID: "bob"}, "admin", "admin"))
}
