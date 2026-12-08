package main

import (
	"context"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/zy84338719/octopus/public"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

// registerSPA 托管内嵌的前端静态资源（public/ 由 frontend 构建产出并随仓库提交）。
// 未命中的非 API 路径回退到 index.html，支持前端 history 路由。
func registerSPA(r *server.Hertz) {
	r.NoRoute(func(ctx context.Context, c *app.RequestContext) {
		p := string(c.Path())

		// API 路径未命中时返回 JSON 404，而不是 SPA 页面
		if strings.HasPrefix(p, "/api/") {
			c.JSON(http.StatusNotFound, map[string]interface{}{
				"code":    404,
				"message": "route not found",
			})
			return
		}

		file := strings.TrimPrefix(path.Clean("/"+p), "/")
		if file != "" {
			if data, err := fs.ReadFile(public.StaticFS, file); err == nil {
				// 带内容哈希的 /assets/* 可永久缓存；其余（index.html、favicon 等）用协商缓存
				if strings.HasPrefix(file, "assets/") {
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					c.Header("Cache-Control", "no-cache")
				}
				c.Data(http.StatusOK, spaContentType(file), data)
				return
			}
		}

		index, err := fs.ReadFile(public.StaticFS, "index.html")
		if err != nil {
			c.String(http.StatusNotFound, "frontend assets not embedded")
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	})
}

func spaContentType(file string) string {
	switch strings.ToLower(path.Ext(file)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	default:
		return "application/octet-stream"
	}
}
