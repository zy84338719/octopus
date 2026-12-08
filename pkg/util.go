package pkg

import (
	"github.com/oekit/authx/uidgen"
	"github.com/oekit/pkg/pagination"
)

// RandomToken 生成 24 位十六进制随机凭证（任务 trigger_token、接入通道 token 共用）。
// 走 oekit uidgen（crypto/rand）；RNG 不可用属进程级致命，uidgen 直接 panic（旧实现的
// 纳秒时间戳兜底会静默降熵，不如显式失败）。
func RandomToken() string {
	return uidgen.RandomHex(12)
}

// NormalizePage 分页参数归一化：page 从 1 开始，pageSize 落入 (0, maxSize]，
// 非法值回退默认大小。maxSize <= 0 表示不设上限。
func NormalizePage(page, pageSize, defaultSize, maxSize int) (int, int) {
	// 口径声明委托上游 oekit/pkg/pagination.Policy：
	//   - 超限语义是「回退默认页长」（OverMaxFallback），不是钳到上限；
	//   - maxSize <= 0 表示不限上限——Policy 用负值表达（0 是「取包级默认 500」）。
	policy := pagination.Policy{
		DefaultPageSize: defaultSize,
		OverMax:         pagination.OverMaxFallback,
	}
	if maxSize > 0 {
		policy.MaxPageSize = maxSize
	} else {
		policy.MaxPageSize = -1
	}
	return policy.Normalize(page, pageSize)
}
