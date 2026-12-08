package octopus_task

import (
	"context"

	taskmodel "github.com/zy84338719/octopus/biz/model/octopus_task"
	"github.com/zy84338719/octopus/internal/dto"
	"github.com/zy84338719/octopus/internal/middleware"
	tasksvc "github.com/zy84338719/octopus/internal/service/task"
	mw "github.com/oekit/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// TaskCreate .
// @router /api/v2/task/create [POST]
func TaskCreate(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskCreateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	svc_ := tasksvc.NewTaskService()
	task, err := svc_.Create(ctx, &req, uid, middleware.GetRole(c))
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, dto.FromTaskTimer(task, 0))
}

// TaskUpdate .
// @router /api/v2/task/update [POST]
func TaskUpdate(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskUpdateReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	svc_ := tasksvc.NewTaskService()
	if err := svc_.Update(ctx, &req, uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// TaskDelete .
// @router /api/v2/task/delete [POST]
func TaskDelete(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskDeleteReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	svc_ := tasksvc.NewTaskService()
	if err := svc_.Delete(ctx, uint(req.ID), uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// TaskList .
// @router /api/v2/task/list [GET]
func TaskList(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskListReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	svc_ := tasksvc.NewTaskService()
	tasks, total, err := svc_.List(ctx, uid, role, int(req.GetPage()), int(req.GetPageSize()),
		req.GetStartCreatedAt(), req.GetEndCreatedAt(), req.GetName(), req.GetStatus())
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}

	sendTimeMap := map[string]string{}
	if len(tasks) > 0 {
		keys := make([]string, len(tasks))
		for i, t := range tasks {
			keys[i] = t.JobKey
		}
		sendTimeMap, _ = svc_.BatchGetSendTimes(ctx, keys)
	}
	middleware.OkList(c, dto.FromTaskTimerList(tasks, sendTimeMap), total)
}

// TaskDetail .
// @router /api/v2/task/detail [GET]
func TaskDetail(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskDetailReq
	if !middleware.BindQuery(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	svc_ := tasksvc.NewTaskService()
	task, err := svc_.Detail(ctx, uint(req.ID), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	sendTime, _ := svc_.GetSendTime(ctx, task.JobKey)
	var triggerTime int64
	if sendTime != "" {
		for _, ch := range sendTime {
			if ch >= '0' && ch <= '9' {
				triggerTime = triggerTime*10 + int64(ch-'0')
			}
		}
	}
	middleware.OkData(c, dto.FromTaskTimer(task, triggerTime))
}

// TaskBatch .
// @router /api/v2/task/batch [POST]
func TaskBatch(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskBatchReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	ids := make([]uint, 0, len(req.Ids))
	for _, id := range req.Ids {
		ids = append(ids, uint(id))
	}
	svc_ := tasksvc.NewTaskService()
	if err := svc_.BatchDelete(ctx, ids, uid, role); err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.Ok(c)
}

// TaskTest 立即执行一次任务（测试发送）
// @router /api/v2/task/test [POST]
func TaskTest(ctx context.Context, c *app.RequestContext) {
	var req taskmodel.TaskTestReq
	if !middleware.Bind(c, &req) {
		return
	}

	uid := middleware.GetUserId(c)
	role := middleware.GetRole(c)
	svc_ := tasksvc.NewTaskService()
	executed, err := svc_.TriggerByID(ctx, uint(req.ID), uid, role)
	if err != nil {
		mw.Fail(ctx, c, err)
		return
	}
	middleware.OkData(c, map[string]interface{}{"executed": executed})
}
