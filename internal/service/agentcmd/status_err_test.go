package agentcmd

import (
	"errors"
	"testing"

	"github.com/zy84338719/octopus/pkg"
)

// TestSentinelErrorsAreBizErrors 钉住哨兵错误的业务码映射（confirm 接口 404/400 语义）
func TestSentinelErrorsAreBizErrors(t *testing.T) {
	var biz *pkg.AppError
	if !errors.As(ErrSessionNotFound, &biz) {
		t.Fatalf("ErrSessionNotFound 应为 BizError，got %T", ErrSessionNotFound)
	}
	if !errors.As(ErrInvalidAction, &biz) {
		t.Fatalf("ErrInvalidAction 应为 BizError，got %T", ErrInvalidAction)
	}
	if !errors.Is(ErrSessionNotFound, ErrSessionNotFound) {
		t.Fatal("errors.Is 对单例哨兵应保持可比")
	}
}
