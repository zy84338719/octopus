// Swagger UI 与 OpenAPI 文档托管（spec 由 script/gen_swagger.py 从 idl/octopus.thrift 生成）。
package swagger

import (
	"context"
	_ "embed"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/hertz-contrib/swagger"
	swaggerFiles "github.com/swaggo/files"
)

//go:embed openapi.yaml
var openapiYAML []byte

// BindSwagger 挂载 /swagger/*any（Swagger UI，前端 /docs 页 iframe 消费）与 /openapi.yaml（原始 spec）。
// 非 /api 路径天然免 JWT（见 JWTAuth 的非 API 跳过逻辑）。
func BindSwagger(h *server.Hertz) {
	h.GET("/swagger/*any", swagger.WrapHandler(
		swaggerFiles.Handler,
		swagger.URL("/openapi.yaml"),
	))

	h.GET("/openapi.yaml", func(c context.Context, ctx *app.RequestContext) {
		ctx.Header("Content-Type", "application/x-yaml")
		ctx.Write(openapiYAML)
	})
}
