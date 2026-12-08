package common

import (
	"github.com/zy84338719/octopus/pkg"
)

// CheckScope 数据可见性校验：admin 全量可见，其余仅本人创建的数据。
// （团队概念已随 zeus 鉴权统一退役）
func CheckScope(ownerUid, uid, role string) error {
	if role == "admin" {
		return nil
	}
	if ownerUid == uid {
		return nil
	}
	return pkg.NewForbidden("无权访问他人数据")
}
