package config

import (
	"os"
	"time"

	oekitconfig "github.com/oekit/core/config"
	"github.com/oekit/logx"
	"github.com/oekit/registry/nacos"
)

var log = logx.NewSlogLogger("octopus")

type OtelConfig struct {
	ExportEndpoint string `yaml:"export_endpoint"`
	Insecure       bool   `yaml:"insecure"`
	Enabled        bool   `yaml:"enabled"`
}

type Config struct {
	Name string `yaml:"Name"`
	Host string `yaml:"Host"`
	Port int    `yaml:"Port"`

	Nacos    nacos.Bootstrap `yaml:"nacos"`
	NNS      NNSConfig       `yaml:"nns"`
	Otel     OtelConfig      `yaml:"otel"`
	Zeus     ZeusConfig      `yaml:"zeus"`
	Server   ServerConfig    `yaml:"server"`
	Dispatch DispatchConfig  `yaml:"dispatch"`
	Outbound OutboundConfig  `yaml:"outbound"`
	Rpc      RpcConfig       `yaml:"rpc"`

	// MySQL 字段保留向后兼容旧配置文件
	MySQL DatabaseConfig `yaml:"mysql"`
	// Database 字段为新的统一数据库配置，优先级高于 MySQL
	Database DatabaseConfig `yaml:"database"`
	Redis    RedisConfig    `yaml:"redis"`
	// EncryptionKey 用于 SecurityConfig 中敏感字段的 AES-256-GCM 加密，建议 32 字节
	EncryptionKey string `yaml:"encryption_key"`
	// EncryptionOldKeys 主密钥轮换期的历史密钥（仅用于解密旧密文；Encrypt 恒用
	// EncryptionKey 封装）。最多 8 把（secretx.MaxOldKeys，超限启动期 fail-fast）。
	// 轮换完成、存量密文全部重封后清空。
	EncryptionOldKeys []string `yaml:"encryption_old_keys"`
}

// ZeusConfig zeus 统一网关鉴权配置。
// 鉴权由 zeus 网关 + iam 负责，octopus 从 X-Auth-* 请求头读取身份。
type ZeusConfig struct {
	// AdminRoleIDs 超管角色 ID 列表（逗号分隔），X-Auth-Role-IDs 包含任一则视为 admin。
	// 与 iam DB 中 role 表的 admin 角色 ID 对齐。默认 "1"。
	AdminRoleIDs string `yaml:"admin_role_ids"`
	// GatewayTrust 网关信任头立证（oekit middleware smartauth #169，opt-in）：
	// X-Auth-* 头的 HMAC 签名/内网来源验证。默认关闭=存量行为（信任边界靠
	// 网络拓扑，网关覆盖写客户端同名头）；开启后呈现立证的请求必须验过才
	// 放行，防直连伪造 X-Auth-* 冒充身份。启动期定版（热更不生效）。
	GatewayTrust GatewayTrustConfig `yaml:"gateway_trust"`
}

// GatewayTrustConfig 网关信任头立证配置（对应 mw.GatewayTrust）。
type GatewayTrustConfig struct {
	// Enabled 总开关，默认 false（存量部署零回归）
	Enabled bool `yaml:"enabled"`
	// Secret HMAC-SHA256 共享密钥——网关注入侧与本校验侧必须同一份。
	// 走 ${GATEWAY_SIGN_SECRET} 环境变量注入，勿写进仓库配置。
	Secret string `yaml:"secret"`
	// TrustedSources 来源立证网段（CIDR 列表，网关/边车所在网段）。
	// 回环缺省可信（TrustLoopback 语义）；CIDR 文法非法启动即失败。
	TrustedSources []string `yaml:"trusted_sources"`
	// TrustLoopback 回环来源是否免签名可信（*bool：缺省/true=回环恒可信；
	// false=回环也必须签名——生产跨容器/同机多租下「签名是唯一立证」时显式
	// 置 false，否则同机任意进程连回环带头即可冒充）。
	TrustLoopback *bool `yaml:"trust_loopback"`
}

// DispatchConfig 发送链路（outbox）配置，缺省值见各 Getter
type DispatchConfig struct {
	// AsyncIngest 入向接入（webhook/alert）异步投递开关，默认开启
	AsyncIngest *bool `yaml:"async_ingest"`
	// WorkerIntervalSec outbox worker 轮询间隔（秒），默认 2
	WorkerIntervalSec int `yaml:"worker_interval_sec"`
	// SendLogRetentionDays send_log 保留天数：终态（success/failed）行超期批量清理，
	// pending/sending 行不受影响；0 = 永久保留（默认，不清理）
	SendLogRetentionDays int `yaml:"send_log_retention_days"`
	// InboxRetentionDays inbox_item 保留天数：已消化（digested_at 非空）且已读的行超期清理；
	// 0 = 永久保留（默认，不清理）。agent hooks 高频事件下建议配 30~90
	InboxRetentionDays int `yaml:"inbox_retention_days"`
	// AgentSessionRetentionDays agent_session 保留天数：终态（done/error）会话超期清理；
	// 0 = 永久保留（默认，不清理）
	AgentSessionRetentionDays int `yaml:"agent_session_retention_days"`
	// AlertTicketRetentionDays alert_ticket 保留天数：resolved 工单超期清理；0 = 永久保留（默认）
	AlertTicketRetentionDays int `yaml:"alert_ticket_retention_days"`
	// IngestRateLimitPerMin 免鉴权入向端点（webhook/alert、task/trigger）
	// 按 token 限速（次/分钟），0 = 默认 120
	IngestRateLimitPerMin int `yaml:"ingest_rate_limit_per_min"`
	// IngestRateLimitDisabled 关闭入站限速（默认开启）；仅限内网可信环境使用
	IngestRateLimitDisabled bool `yaml:"ingest_rate_limit_disabled"`
}

// GetAsyncIngest 入向接入是否异步投递（未配置默认开启）
func (c DispatchConfig) GetAsyncIngest() bool {
	return c.AsyncIngest == nil || *c.AsyncIngest
}

// GetWorkerInterval worker 轮询间隔
func (c DispatchConfig) GetWorkerInterval() time.Duration {
	if c.WorkerIntervalSec <= 0 {
		return 2 * time.Second
	}
	return time.Duration(c.WorkerIntervalSec) * time.Second
}

// GetIngestRateLimitPerMin 入向端点按 token 限速阈值（次/分钟），默认 120
func (c DispatchConfig) GetIngestRateLimitPerMin() int {
	if c.IngestRateLimitPerMin <= 0 {
		return 120
	}
	return c.IngestRateLimitPerMin
}

// RpcConfig 对内 RPC（Kitex）监听配置。服务间调用一律走 RPC（契约 idl/octopus_rpc.thrift），
// 外部（浏览器/集成方/webhook）走 hz HTTP。端口约定：k8s 统一 RPC 9090 / HTTP 8080；
// 本地调试各服务独立端口（octopus：RPC 19016 / HTTP 19015）。
type RpcConfig struct {
	// Port RPC 监听端口；0 = 默认 9090
	Port int `yaml:"port"`
}

// GetPort RPC 端口：显式配置优先，否则默认 9090
func (c RpcConfig) GetPort() int {
	if c.Port > 0 {
		return c.Port
	}
	return 9090
}

// OutboundConfig 出站 SSRF 防护豁免配置（默认全不豁免 = 最严口径）。
// 自建集群里 webhook 通道常需指向内网工具（Alertmanager 回调、内网 IM 网关），
// 默认防护会拒绝全部私网目标——按需显式豁免。启动时生效，热更需重启。
type OutboundConfig struct {
	// AllowPrivate 放行全部内网/loopback 地址（等价测试口径；仅限内网可信环境）
	AllowPrivate bool `yaml:"allow_private"`
	// AllowCIDRs 按网段显式豁免（如 ["10.20.0.0/16"]）；文法非法启动即失败
	AllowCIDRs []string `yaml:"allow_cidrs"`
	// AllowDomains 按域名豁免（等于或点分后缀命中："example.com" 放行 "api.example.com"）
	AllowDomains []string `yaml:"allow_domains"`
}

// ServerConfig HTTP 服务加固配置（超时与请求体上限），缺省值见各 Getter。
// Hertz 内置默认（读 3 分钟）偏宽松，显式收紧以限制慢速连接占用。
type ServerConfig struct {
	// ReadTimeoutSec 读超时（秒），默认 30
	ReadTimeoutSec int `yaml:"read_timeout_sec"`
	// WriteTimeoutSec 写超时（秒），默认 30
	WriteTimeoutSec int `yaml:"write_timeout_sec"`
	// IdleTimeoutSec keep-alive 空闲超时（秒），默认 120
	IdleTimeoutSec int `yaml:"idle_timeout_sec"`
	// MaxRequestBodyMB 请求体上限（MB），默认 4（与 Hertz 内置默认一致）
	MaxRequestBodyMB int `yaml:"max_request_body_mb"`
	// ExitWaitTimeoutSec HTTP 连接排空上限（秒，h.Shutdown 以 ExitWaitTime 截断），
	// 同时是 RunServer 注册资源的单阶段关闭预算。teardown 其余阶段（svc/otel/nns）
	// 在排空后独立计预算，不吃本值。默认 45
	ExitWaitTimeoutSec int `yaml:"exit_wait_timeout_sec"`
}

// GetReadTimeout 读超时，默认 30s
func (c ServerConfig) GetReadTimeout() time.Duration {
	if c.ReadTimeoutSec <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.ReadTimeoutSec) * time.Second
}

// GetWriteTimeout 写超时，默认 30s
func (c ServerConfig) GetWriteTimeout() time.Duration {
	if c.WriteTimeoutSec <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.WriteTimeoutSec) * time.Second
}

// GetIdleTimeout keep-alive 空闲超时，默认 120s
func (c ServerConfig) GetIdleTimeout() time.Duration {
	if c.IdleTimeoutSec <= 0 {
		return 120 * time.Second
	}
	return time.Duration(c.IdleTimeoutSec) * time.Second
}

// GetMaxRequestBodyBytes 请求体上限（字节），默认 4MB
func (c ServerConfig) GetMaxRequestBodyBytes() int {
	if c.MaxRequestBodyMB <= 0 {
		return 4 << 20
	}
	return c.MaxRequestBodyMB << 20
}

// GetExitWaitTimeout 优雅停机总预算，默认 45s
func (c ServerConfig) GetExitWaitTimeout() time.Duration {
	if c.ExitWaitTimeoutSec <= 0 {
		return 45 * time.Second
	}
	return time.Duration(c.ExitWaitTimeoutSec) * time.Second
}

type NNSConfig struct {
	Enabled  bool                        `yaml:"enabled"`
	MockMode bool                        `yaml:"mock_mode"`
	Services map[string]NNSServiceConfig `yaml:"services"`
}

type NNSServiceConfig struct {
	StaticInstances []NNSInstanceConfig `yaml:"static_instances"`
}

type NNSInstanceConfig struct {
	IP   string `yaml:"ip"`
	Port uint64 `yaml:"port"`
}

// DatabaseConfig 通用数据库配置，支持 mysql、sqlite、postgres
type DatabaseConfig struct {
	Driver string `yaml:"driver"` // mysql, sqlite, postgres（默认 mysql）
	Enable bool   `yaml:"enable"`
	// MySQL / PostgreSQL 通用字段
	Path         string `yaml:"path"`
	Port         string `yaml:"port"`
	Config       string `yaml:"config"`
	DbName       string `yaml:"db-name"`
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	MaxIdleConns int    `yaml:"max-idle-conns"`
	MaxOpenConns int    `yaml:"max-open-conns"`
	// SQLite 专用字段
	SqlitePath string `yaml:"sqlite-path"` // SQLite 文件路径，默认 data/octopus.db
}

// MySQLConfig 别名，向后兼容
type MySQLConfig = DatabaseConfig

// GetDatabaseConfig 返回实际使用的数据库配置。
// 若 Database.Driver 不为空（显式配置了 database 块），则使用 Database；
// 否则回退到 MySQL 配置，并将 Driver 默认补全为 "mysql"。
func (c *Config) GetDatabaseConfig() DatabaseConfig {
	if c.Database.Driver != "" {
		return c.Database
	}
	cfg := c.MySQL
	if cfg.Driver == "" {
		cfg.Driver = "mysql"
	}
	return cfg
}

type RedisConfig struct {
	Enable   bool   `yaml:"enable"`
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

func LoadConfig(env string) *Config {
	// WithStrict 严格模式：未知键拒载（错误带嵌套路径 + 合法键清单 + 拼写建议）——
	// 模板/本地 YAML 的键名笔误（如历史上的 host/user/dbname 对不上结构体 tag）
	// 在启动期即失败暴露，不再静默以零值起服
	cfg, err := oekitconfig.LoadBootstrap[Config](env, oekitconfig.WithStrict())
	if err != nil {
		log.Errorf("Failed to load config: %v", err)
		os.Exit(1)
	}
	if cfg.Host == "" {
		cfg.Host = "0.0.0.0"
	}
	if cfg.Port == 0 {
		cfg.Port = 8080
	}
	return cfg
}
