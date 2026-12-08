package engine

// 进程级默认发送设施：由装配层（internal/svc）完成依赖注入后发布，
// 供 service/handler 层使用，避免它们反向 import 装配层 svc。
//
// 启动顺序保证：svc.InitServiceContext 在 HTTP server 开始对外服务前完成赋值，
// 之后运行期只读、不再变更，无需加锁。
var (
	// DefaultDispatcher 同步发送入口（/api/v2/send、task trigger、同步扇出）
	DefaultDispatcher *ChannelDispatcher
	// DefaultOutbox 异步投递 worker（alert 接入落队、升级/提醒巡检）
	DefaultOutbox *OutboxWorker
)
