package octopus_task

import (
	"context"

	"github.com/zy84338719/octopus/internal/middleware"
	tasksvc "github.com/zy84338719/octopus/internal/service/task"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// TaskTrigger zeus task HTTP 执行器回调入口：调度已委托 zeus task，
// 到点回调本端点执行一次任务发送。token 即任务凭证（路径携带，等同告警接入通道）。
// @router /api/v2/task/trigger/:token [POST]
func TaskTrigger(ctx context.Context, c *app.RequestContext) {
	token := c.Param("token")
	if token == "" {
		mw.ErrorResp(c, 400, "token is required")
		return
	}

	svc_ := tasksvc.NewTaskService()
	task, err := svc_.TriggerByToken(ctx, token)
	if err != nil {
		// ErrNotFound（无效 token）等经统一错误映射返回
		mw.Fail(ctx, c, err)
		return
	}

	executed, err := tasksvc.Execute(ctx, task)
	if err != nil {
		// 返回非 2xx，让 zeus task 的失败重试/告警机制接管
		mw.ErrorResp(c, 500, "task execute failed: "+err.Error())
		return
	}
	if !executed {
		middleware.OkData(c, map[string]interface{}{"executed": false, "message": "skipped by holiday policy"})
		return
	}
	middleware.OkData(c, map[string]interface{}{"executed": true, "message": "ok"})
}
