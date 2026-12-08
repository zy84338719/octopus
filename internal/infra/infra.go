// Package infra 进程级基础设施句柄：DB、Redis 与运行时配置快照。
//
// 由装配层（internal/svc）在启动时填充一次，其余各层只读。
// 存在意义：让 service/engine/handler 依赖这个最底层的句柄包，
// 而不是反向依赖装配层 svc（装配层依赖全部业务包，方向不可颠倒）。
package infra

import (
	oekitconfig "github.com/oekit/core/config"
	"github.com/oekit/redisx"

	"github.com/zy84338719/octopus/internal/config"

	"gorm.io/gorm"
)

// DB / Redis 由 svc.InitServiceContext 在启动时赋值（未启用对应组件时保持 nil）。
var (
	DB    *gorm.DB
	Redis *redisx.Client
)

// configSnap 运行时配置快照：Nacos 热更整体替换指针，
// 读取方（如 ingestguard 的限速配置判断）无锁读取，避免数据竞争。
// 收编 core#49 config.Snapshot（v0.13.0）——本地 infra.Snapshot 泛型包装退役
var configSnap = oekitconfig.NewSnapshot(&config.Config{})

// SetConfig 发布配置快照（启动时与 Nacos 热更回调各调用一次）
func SetConfig(cfg *config.Config) {
	configSnap.Publish(cfg)
}

// GetConfig 读取当前配置快照（永不返 nil：零值兜底，读取方免判空）
func GetConfig() *config.Config {
	return configSnap.Get()
}
