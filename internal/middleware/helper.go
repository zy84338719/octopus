package middleware

import (
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

func Bind(c *app.RequestContext, req interface{}) bool {
	if err := c.BindJSON(req); err != nil {
		mw.ErrorResp(c, 400, "invalid request: "+err.Error())
		return false
	}
	return true
}

func BindQuery(c *app.RequestContext, req interface{}) bool {
	if err := c.BindQuery(req); err != nil {
		mw.ErrorResp(c, 400, "invalid request: "+err.Error())
		return false
	}
	return true
}

func Ok(c *app.RequestContext) {
	mw.SuccessResp(c, nil)
}

func OkData(c *app.RequestContext, data interface{}) {
	mw.SuccessResp(c, data)
}

func OkList(c *app.RequestContext, list interface{}, total int64) {
	mw.SuccessResp(c, map[string]interface{}{
		"list":  list,
		"total": total,
	})
}
