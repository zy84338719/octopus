// Package pkg 提供 octopus 共享的业务层基础类型。
//
// 业务错误统一使用 oekit BizError（type alias 保持 *pkg.AppError 类型断言兼容）。
package pkg

import oekiterrors "github.com/oekit/pkg/errors"

// AppError 是 oekit BizError 的 type alias，保持 *pkg.AppError 旧类型断言兼容。
//
// 中间件 helper.go 用 `errors.As(err, &appErr)` 兼容 oekit/pkg/errors BizError，
// 因为 alias 后 *AppError 与 *oekiterrors.BizError 实际是同一类型。
type AppError = oekiterrors.BizError

// NewBadRequest 创建 400 业务错误。
func NewBadRequest(message string) *AppError {
	return oekiterrors.NewBadRequestError(message)
}

// NewNotFound 创建 404 业务错误。
func NewNotFound(message string) *AppError {
	return oekiterrors.NewNotFoundError(message)
}

// NewForbidden 创建 403 业务错误。
func NewForbidden(message string) *AppError {
	return oekiterrors.NewForbiddenError(message)
}

// NewInternalError 包装 err 为 500 业务错误（message 含原始 err 信息）。
func NewInternalError(err error) *AppError {
	if err == nil {
		return oekiterrors.NewBizError(500, "internal server error")
	}
	return oekiterrors.NewBizError(500, err.Error())
}
