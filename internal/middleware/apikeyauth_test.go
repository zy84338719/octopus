package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	apikeymodel "github.com/zy84338719/octopus/biz/model/octopus_apikey"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	apikeysvc "github.com/zy84338719/octopus/internal/service/apikey"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/test/assert"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/glebarez/sqlite"
	mw "github.com/oekit/middleware"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func ptrI32P(v int32) *int32 { return &v }

func newApiKeyTestService(t *testing.T) *apikeysvc.ApiKeyService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.Nil(t, err)
	t.Cleanup(func() {
		if sqlDB, cerr := db.DB(); cerr == nil {
			_ = sqlDB.Close()
		}
	})
	require.Nil(t, repomysql.AutoMigrate(db))
	repomysql.SetDB(db)
	repository.Default = &repository.RepoContainer{
		ApiKey: repomysql.NewApiKeyRepo(),
	}
	t.Cleanup(func() { repository.Default = nil })
	apikeysvc.ResetTouchThrottle()
	return apikeysvc.NewApiKeyService()
}

type keyAuthCapture struct {
	uid    string
	role   string
	forged string
}

func setupKeyAuthServer(t *testing.T, capture *keyAuthCapture) *server.Hertz {
	t.Helper()
	h := server.Default(server.WithHostPorts("127.0.0.1:0"))
	// 身份链（与 main.go 生产装配同形）：覆写口 fail-closed——未注册身份链时
	// OverrideTrustedClaims 拒绝，全部 ext 请求会 401
	h.Use(mw.TrustedHeadersIdentity(mw.TrustedIdentityConfig{
		AdminRoles: ParseAdminRoles(""),
		Missing:    mw.AnonymousClaims,
	}))
	h.POST("/ext/echo", append([]app.HandlerFunc{APIKeyAuth()}, func(ctx context.Context, c *app.RequestContext) {
		capture.uid = GetUserId(c)
		capture.role = GetRole(c)
		capture.forged = string(c.GetHeader("X-Auth-Role-IDs"))
		c.String(http.StatusOK, "ok")
	})...)
	return h
}

func TestAPIKeyAuthFlow(t *testing.T) {
	ResetAPIKeyLimiters()
	svc := newApiKeyTestService(t)
	capture := &keyAuthCapture{}
	h := setupKeyAuthServer(t, capture)

	// 创建一把真实 key（归属 user-owner）
	full, _, err := svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{
		Name:            "it",
		RateLimitPerMin: ptrI32P(60),
	}, "user-owner", "")
	require.Nil(t, err)

	// 1. 缺 header → 401
	w := ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil)
	assert.DeepEqual(t, http.StatusUnauthorized, w.Code)

	// 2. 无效 key → 401
	w = ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil,
		ut.Header{Key: "X-API-Key", Value: "ok_" + strings.Repeat("0", 40)})
	assert.DeepEqual(t, http.StatusUnauthorized, w.Code)

	// 3. 伪造管理员身份头 + 有效 key：伪造头必须被剥掉，身份以 key 归属人为准
	w = ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil,
		ut.Header{Key: "X-API-Key", Value: full},
		ut.Header{Key: "X-Auth-Role-IDs", Value: "1"},
		ut.Header{Key: "X-Auth-User-ID", Value: "attacker"},
	)
	assert.DeepEqual(t, http.StatusOK, w.Code)
	assert.DeepEqual(t, "user-owner", capture.uid)
	require.NotEqual(t, "admin", capture.role, "forged admin role must not escalate")
	assert.DeepEqual(t, "", capture.forged)

	// 4. Bearer 形式同样可用
	w = ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil,
		ut.Header{Key: "Authorization", Value: "Bearer " + full})
	assert.DeepEqual(t, http.StatusOK, w.Code)
	assert.DeepEqual(t, "user-owner", capture.uid)
}

func TestAPIKeyAuthDisabledKey(t *testing.T) {
	ResetAPIKeyLimiters()
	svc := newApiKeyTestService(t)
	h := setupKeyAuthServer(t, &keyAuthCapture{})

	full, item, err := svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{Name: "d"}, "user-d", "")
	require.Nil(t, err)
	row, err := repository.Default.ApiKey.FindById(t.Context(), uint(item.GetID()))
	require.Nil(t, err)
	row.Enabled = false
	require.Nil(t, repository.Default.ApiKey.Update(t.Context(), row))

	w := ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil, ut.Header{Key: "X-API-Key", Value: full})
	assert.DeepEqual(t, http.StatusUnauthorized, w.Code)
}

func TestAPIKeyAuthRateLimit(t *testing.T) {
	ResetAPIKeyLimiters()
	svc := newApiKeyTestService(t)
	h := setupKeyAuthServer(t, &keyAuthCapture{})

	// 每分钟 1 次、burst 10：第 11 次起 429
	full, _, err := svc.Create(t.Context(), &apikeymodel.ApiKeyCreateReq{
		Name:            "rl",
		RateLimitPerMin: ptrI32P(1),
	}, "user-rl", "")
	require.Nil(t, err)

	for i := 0; i < 10; i++ {
		w := ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil, ut.Header{Key: "X-API-Key", Value: full})
		require.Equal(t, http.StatusOK, w.Code, fmt.Sprintf("request %d should pass", i+1))
	}
	w := ut.PerformRequest(h.Engine, "POST", "/ext/echo", nil, ut.Header{Key: "X-API-Key", Value: full})
	assert.DeepEqual(t, http.StatusTooManyRequests, w.Code)
	require.True(t, len(w.Header().Get("Retry-After")) > 0, "must carry Retry-After")
	// 等异步 TouchLastUsed goroutine 收尾，避免与 TempDir 清理竞态
	time.Sleep(100 * time.Millisecond)
}
