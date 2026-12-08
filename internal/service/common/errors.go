package common

import (
	"errors"

	"github.com/zy84338719/octopus/pkg"
)

var (
	ErrNotFound                   = pkg.NewNotFound("record not found")
	ErrSystemPlatformCannotDelete = pkg.NewBadRequest("系统预置平台不可删除")
	ErrPlatformHasBots            = pkg.NewBadRequest("存在关联机器人，请先删除")
	ErrAdapterManagerNotInit      = pkg.NewInternalError(errors.New("adapter manager not initialized"))
	ErrMissingParams              = pkg.NewBadRequest("platform_type or payload_template is required")
)
