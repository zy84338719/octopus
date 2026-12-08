package webhook

import (
	"fmt"
)

// ZeusTaskPayload zeus 定时任务平台推送的任务告警 payload
// （zeus task 服务失败告警：POST Notify.OctopusURL）
type ZeusTaskPayload struct {
	Source string        `json:"source"` // 固定为 "zeus-task"
	Event  string        `json:"event"`  // task_failed / task_trigger_failed
	Task   *ZeusTaskInfo `json:"task"`
	Run    *ZeusTaskRun  `json:"run"`
	Error  string        `json:"error"` // task_trigger_failed 时的触发错误
}

// ZeusTaskInfo 告警关联的任务定义
type ZeusTaskInfo struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Cron                string `json:"cron"`
	URL                 string `json:"url"`
	ConsecutiveFailures int    `json:"consecutiveFailures"`
}

// ZeusTaskRun 告警关联的执行记录（task_failed 时存在）
type ZeusTaskRun struct {
	ID         int64  `json:"id"`
	Error      string `json:"error"`
	HTTPStatus int    `json:"httpStatus"`
	DurationMs int64  `json:"durationMs"`
}

// ZeusMessage 解析后的 zeus 任务告警消息变量
type ZeusMessage struct {
	Event               string `json:"event"`
	Source              string `json:"source"`
	Title               string `json:"title"`
	TaskID              string `json:"taskId"`
	TaskName            string `json:"taskName"`
	TaskCron            string `json:"taskCron"`
	TaskURL             string `json:"taskUrl"`
	ConsecutiveFailures string `json:"consecutiveFailures"`
	RunID               string `json:"runId"`
	Error               string `json:"error"`
	HTTPStatus          string `json:"httpStatus"`
	DurationMs          string `json:"durationMs"`
}

// ParseZeusPayload 解析 zeus 任务告警 payload 为模板变量结构
func ParseZeusPayload(payload *ZeusTaskPayload) *ZeusMessage {
	msg := &ZeusMessage{
		Event:  payload.Event,
		Source: payload.Source,
	}
	if msg.Event == "" {
		msg.Event = "task_failed"
	}
	if msg.Source == "" {
		msg.Source = "zeus-task"
	}

	if payload.Task != nil {
		msg.TaskID = fmt.Sprintf("%d", payload.Task.ID)
		msg.TaskName = payload.Task.Name
		msg.TaskCron = payload.Task.Cron
		msg.TaskURL = payload.Task.URL
		if payload.Task.ConsecutiveFailures > 0 {
			msg.ConsecutiveFailures = fmt.Sprintf("%d", payload.Task.ConsecutiveFailures)
		}
	}

	if payload.Run != nil {
		msg.RunID = fmt.Sprintf("%d", payload.Run.ID)
		msg.Error = payload.Run.Error
		if payload.Run.HTTPStatus > 0 {
			msg.HTTPStatus = fmt.Sprintf("%d", payload.Run.HTTPStatus)
		}
		if payload.Run.DurationMs > 0 {
			msg.DurationMs = fmt.Sprintf("%d", payload.Run.DurationMs)
		}
	}
	// task_trigger_failed 无 run 记录，错误在顶层
	if msg.Error == "" {
		msg.Error = payload.Error
	}

	// 标题与任务标识回退
	taskLabel := msg.TaskName
	if taskLabel == "" {
		taskLabel = "#" + msg.TaskID
	}
	switch msg.Event {
	case "task_trigger_failed":
		msg.Title = fmt.Sprintf("Zeus 任务连续触发失败: %s", taskLabel)
	default:
		msg.Title = fmt.Sprintf("Zeus 任务执行失败: %s", taskLabel)
	}

	return msg
}

// ToVariables 转换为模板变量 map
func (m *ZeusMessage) ToVariables() map[string]string {
	return map[string]string{
		"event":               m.Event,
		"source":              m.Source,
		"title":               m.Title,
		"taskId":              m.TaskID,
		"taskName":            m.TaskName,
		"taskCron":            m.TaskCron,
		"taskUrl":             m.TaskURL,
		"consecutiveFailures": m.ConsecutiveFailures,
		"runId":               m.RunID,
		"error":               m.Error,
		"httpStatus":          m.HTTPStatus,
		"durationMs":          m.DurationMs,
	}
}
