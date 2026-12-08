package repository

// InboxFilter 收件箱查询条件（uid/role 为必填 scope，其余可选）。
// 定义在接口层而非实现包（repository/mysql），避免接口签名泄漏实现类型。
type InboxFilter struct {
	Uid        string
	Role       string
	UnreadOnly bool
	Source     string
	Priority   string
	Page       int
	PageSize   int
}
