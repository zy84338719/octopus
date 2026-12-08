package main

import (
	"context"

	"github.com/oekit/hertz/health"
	"github.com/oekit/hertz/health/redischeck"
	"github.com/oekit/hertz/metrics"
	mw "github.com/oekit/middleware"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/middleware"
	"github.com/zy84338719/octopus/swagger"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

// healthCheckers 就绪检查项：DB 必查；Redis 启用才查。Checker 内置 1s 超时，
// DB 不可达时 /health 返回非 200，k8s readiness 摘流量而 liveness（/ping）不受影响。
func healthCheckers() []*health.Checker {
	var checkers []*health.Checker
	if infra.DB != nil {
		if sqlDB, err := infra.DB.DB(); err == nil {
			checkers = append(checkers, health.NamedDBChecker("db", sqlDB))
		}
	}
	if infra.Redis != nil {
		// hertz v0.6 起 Redis checker 助手迁至 health/redischeck 子包
		checkers = append(checkers, redischeck.NamedRedisChecker("redis", infra.Redis.Client()))
	}
	return checkers
}

func customizedRegister(r *server.Hertz) {
	swagger.BindSwagger(r)

	health.RegisterHealthRoutes(r, health.WithCheckers(healthCheckers()...))

	r.GET("/metrics", metrics.MetricsHandler())

	// 当前登录身份（zeus 模式下来自 JWT claims，本地回退模式来自 header）
	r.GET("/api/v2/user/info", func(ctx context.Context, c *app.RequestContext) {
		mw.SuccessResp(c, map[string]interface{}{
			"userId":   middleware.GetUserId(c),
			"username": middleware.GetUsername(c),
			"role":     middleware.GetRole(c),
		})
	})

	// 托管内嵌前端（未匹配的 /api/* 返回 JSON 404，其余回退 index.html）
	registerSPA(r)
}
