package svc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/oekit/concurrency/async"
	"github.com/oekit/gormx"
	"github.com/oekit/logx"
	"github.com/oekit/redisx"
	"github.com/oekit/registry/nacos"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/config"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	repomysql "github.com/zy84338719/octopus/internal/repository/mysql"
	"github.com/zy84338719/octopus/pkg/crypto"
)

var log = logx.NewSlogLogger("octopus")

// ServiceContext 装配产物：配置、基础设施与发送设施（进程级共享句柄在 internal/infra 与
// engine.Default* 上发布，业务层从那里读取；本结构仅供 main 取启动参数）
type ServiceContext struct {
	Config            *config.Config
	DB                *gorm.DB
	Redis             *redisx.Client
	NacosConfigClient config_client.IConfigClient
	Dispatcher        *engine.ChannelDispatcher
	Outbox            *engine.OutboxWorker

	outboxCancel context.CancelFunc
	outboxDone   chan struct{}
}

// initDatabase 根据配置初始化数据库，支持 mysql、sqlite、postgres 多驱动
func initDatabase(cfg config.DatabaseConfig) (*gorm.DB, error) {
	var dialector gorm.Dialector

	switch cfg.Driver {
	case "sqlite":
		sqlitePath := cfg.SqlitePath
		if sqlitePath == "" {
			sqlitePath = "data/octopus.db"
		}
		if err := os.MkdirAll(filepath.Dir(sqlitePath), 0755); err != nil {
			return nil, fmt.Errorf("create sqlite dir failed: %w", err)
		}
		// busy_timeout：outbox worker/API/bot 巡检并发写撞锁时等待而非立即报 database is locked；
		// WAL：读写不互斥。已带查询参数的 DSN（测试内存库等）不重复追加。
		// 驱动为 glebarez 纯 Go（无 CGO——生产构建 CGO_ENABLED=0，mattn 驱动会直接 panic），
		// pragma 写法与 mattn 的 _busy_timeout/_journal_mode 不通用
		sqliteDSN := sqlitePath
		if !strings.Contains(sqliteDSN, "?") {
			sqliteDSN += "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
		}
		dialector = sqlite.Open(sqliteDSN)
	case "postgres":
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s %s",
			cfg.Path, cfg.Port, cfg.Username, cfg.Password, cfg.DbName, cfg.Config)
		dialector = postgres.Open(dsn)
	default: // "mysql" 或空字符串均使用 MySQL
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?%s",
			cfg.Username, cfg.Password, cfg.Path, cfg.Port, cfg.DbName, cfg.Config)
		dialector = mysql.Open(dsn)
	}

	// SQLite 不配置连接池（文件型数据库无需连接池）；其余驱动走 oekit gormx 连接池选项
	opts := []gormx.OpenOption{gormx.WithGormOptions(&gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})}
	if cfg.Driver != "sqlite" {
		maxIdle := cfg.MaxIdleConns
		if maxIdle == 0 {
			maxIdle = 10
		}
		maxOpen := cfg.MaxOpenConns
		if maxOpen == 0 {
			maxOpen = 100
		}
		opts = append(opts, gormx.WithConnectionPool(maxOpen, maxIdle, time.Hour))
	}
	db, err := gormx.Open(dialector, opts...)
	if err != nil {
		return nil, err
	}

	return db, nil
}

// InitServiceContext 初始化全部进程级资源：配置（含 Nacos 热更）→ Redis → DB/仓储 →
// 双向机器人 → 通道适配器 → 发送设施（dispatcher/outbox）。
// 顺序约束：Redis 必须先于机器人装配（游标持久化依赖）；仓储必须先于发送设施。
func InitServiceContext(cfg *config.Config) *ServiceContext {
	infra.SetConfig(cfg)
	svcCtx := &ServiceContext{Config: cfg}

	// 0. Nacos：优先拉取远程配置（未配置地址或失败时回退本地 yaml）
	svcCtx.initNacosConfig(cfg)

	// 初始化加密密钥（secretx.KeyRing：primary 封装 + 历史钥解封，支持主密钥轮换）
	if cfg.EncryptionKey != "" {
		if err := crypto.SetKeyRing(cfg.EncryptionKey, cfg.EncryptionOldKeys...); err != nil {
			log.Errorf("Encryption keyring invalid: %v", err)
			os.Exit(1)
		}
		log.Infof("Encryption key initialized (old keys: %d)", len(cfg.EncryptionOldKeys))
	}

	// 出站 SSRF 防护豁免（配置驱动，默认全不豁免；CIDR 文法非法 fail-fast）
	if err := infra.ConfigureOutboundGuard(cfg.Outbound.AllowPrivate, cfg.Outbound.AllowCIDRs, cfg.Outbound.AllowDomains); err != nil {
		log.Errorf("Outbound guard config invalid: %v", err)
		os.Exit(1)
	}

	// 初始化 Redis（须在机器人装配之前：长轮询游标持久化依赖 Redis）。
	// oekit redisx 带生产默认值：拨号 3s / 读写 2s / 池超时 3s / MinIdleConns 2——
	// 裸 NewClient 零超时，Redis 抖动会无限期挂住调用方 worker
	if cfg.Redis.Enable {
		client, err := redisx.NewClientFromAddr(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
		if err != nil {
			log.Errorf("Redis init failed: %v (redis disabled)", err)
		} else {
			infra.Redis = client
			log.Infof("Redis connected")
		}
	}

	// 数据库及其上的全部进程级设施
	dbCfg := cfg.GetDatabaseConfig()
	if dbCfg.Enable {
		db, err := initDatabase(dbCfg)
		if err != nil {
			log.Errorf("Failed to connect to database (driver: %s): %v", dbCfg.Driver, err)
			os.Exit(1)
		}
		infra.DB = db
		log.Infof("Database connected (driver: %s)", dbCfg.Driver)

		repository.Default = assembleRepositories(db)
		log.Infof("Repository container initialized")

		migrateAndSeed(db)

		// 双向机器人长连接管理器（企微/飞书/ClawBot/Telegram）
		setupBotManagers()

		setupAdapterManagers(db)

		svcCtx.Dispatcher = engine.NewChannelDispatcher(repository.Default)
		engine.DefaultDispatcher = svcCtx.Dispatcher

		svcCtx.startOutboxWorker(cfg)
	}

	svcCtx.DB = infra.DB
	svcCtx.Redis = infra.Redis
	return svcCtx
}

// initNacosConfig 初始化 Nacos 客户端、加载远程配置并订阅热更；任一步失败仅告警并继续用本地 yaml
func (s *ServiceContext) initNacosConfig(cfg *config.Config) {
	if cfg.Nacos.Addr == "" {
		log.Info("[nacos] addr not configured, using local yaml only")
		return
	}
	configClient, err := nacos.NewConfigClient(cfg.Nacos)
	if err != nil {
		log.Warnf("[nacos] init config client failed: %v, skip nacos integration", err)
		return
	}
	s.NacosConfigClient = configClient
	log.Infof("[nacos] clients initialized, namespace=%s", cfg.Nacos.NamespaceId)

	if err := nacos.LoadAndMerge(context.Background(), configClient, cfg.Nacos, cfg); err != nil {
		log.Warnf("[nacos] load and merge config failed: %v, using local yaml", err)
	} else {
		s.Config = cfg
		infra.SetConfig(cfg)
		log.Infof("[nacos] config loaded from nacos dataId=%s", cfg.Nacos.DataId)
	}

	// 热更监听与首拉成败无关：本地 yaml 启动后，配置发布到 Nacos 仍会生效。
	// registry/nacos v0.9.0 起 Listen 退役改 ListenCtx（ctx 显式化，registry#280）；
	// 监听生命周期 = 进程生命周期（取消由 Nacos 客户端关闭兜底），注册失败显式告警。
	if err := nacos.ListenCtx(context.Background(), configClient, cfg.Nacos, cfg, func(updated *config.Config) {
		s.Config = updated
		infra.SetConfig(updated)
		log.Infof("[nacos] config reloaded dynamically")
	}); err != nil {
		log.Warnf("[nacos] listen config failed: %v", err)
	}
}

// migrateAndSeed 建表 + 预置 BotType/MsgTemplate/通用通知模板 + 一次性数据修正
func migrateAndSeed(db *gorm.DB) {
	if err := repomysql.AutoMigrate(db); err != nil {
		log.Errorf("AutoMigrate failed: %v", err)
		os.Exit(1)
	}
	if err := repomysql.SeedBotTypes(db); err != nil {
		log.Warnf("SeedBotTypes failed: %v", err)
	}
	if err := repomysql.SeedMsgTemplates(db); err != nil {
		log.Warnf("SeedMsgTemplates failed: %v", err)
	}
	if err := repomysql.SeedCommonTemplates(db); err != nil {
		log.Warnf("SeedCommonTemplates failed: %v", err)
	}
	repomysql.MigrateUidTeamId(db)
}

// setupAdapterManagers 装配平台模板适配器（bot_type 表加载）与通道适配器注册表
func setupAdapterManagers(db *gorm.DB) {
	adapterMgr := adapter.NewAdapterManager()
	// bot_type 表加载在此完成（AdapterManager 只依赖视图接口，不碰 DB）
	var botTypes []models.BotType
	if err := db.Find(&botTypes).Error; err != nil {
		log.Warnf("load bot types failed: %v", err)
	} else {
		botViews := make([]adapter.BotTypeView, len(botTypes))
		for i := range botTypes {
			botViews[i] = &botTypes[i]
		}
		adapterMgr.LoadFromBotTypes(botViews)
	}
	adapter.SetDefaultManager(adapterMgr)
	log.Infof("AdapterManager initialized")

	adapter.InitChannelAdapters()
	log.Infof("ChannelAdapters initialized")
}

// startOutboxWorker 配置并后台启动异步投递 worker（Shutdown 经 outboxCancel 优雅停止）
func (s *ServiceContext) startOutboxWorker(cfg *config.Config) {
	s.Outbox = engine.NewOutboxWorker(repository.Default)
	s.Outbox.Interval = cfg.Dispatch.GetWorkerInterval()
	s.Outbox.EscalateInterval = 30 * time.Second
	s.Outbox.LogRetentionDays = cfg.Dispatch.SendLogRetentionDays
	s.Outbox.InboxRetentionDays = cfg.Dispatch.InboxRetentionDays
	s.Outbox.AgentSessionRetentionDays = cfg.Dispatch.AgentSessionRetentionDays
	s.Outbox.AlertTicketRetentionDays = cfg.Dispatch.AlertTicketRetentionDays
	engine.DefaultOutbox = s.Outbox

	workerCtx, cancel := context.WithCancel(context.Background())
	s.outboxCancel = cancel
	s.outboxDone = make(chan struct{})
	// GoSafe 兜底 panic：worker 内 panic 不再杀进程，done 仍会关闭（本函数 defer 先于外层 recover 执行），停机不悬挂
	async.GoSafe(func() {
		defer close(s.outboxDone)
		s.Outbox.Run(workerCtx)
	})
	log.Infof("Outbox worker started (interval=%s, async_ingest=%v)", s.Outbox.Interval, cfg.Dispatch.GetAsyncIngest())
}

// Shutdown 停机钩子：停止后台 goroutine（outbox worker / bot 巡检循环）并等待当轮结束。
// ctx 取消会让进行中的一轮快速失败，被认领的 send_log 行停在 sending，
// 由陈旧行回收机制（5 分钟放回队列）兜底，不丢消息。
func (s *ServiceContext) Shutdown(ctx context.Context) {
	if s.outboxCancel != nil {
		s.outboxCancel()
		select {
		case <-s.outboxDone:
		case <-ctx.Done():
			log.Warnf("outbox worker drain timed out")
		}
	}
	StopBotLoops(ctx)
}

// assembleRepositories 构建仓储容器（全部字段必须装配，漏配会在调用处 nil panic）
func assembleRepositories(db *gorm.DB) *repository.RepoContainer {
	repomysql.SetDB(db)
	return &repository.RepoContainer{
		Channel:     repomysql.NewChannelRepo(),
		MsgTemplate: repomysql.NewMsgTemplateRepo(),
		TaskTimer:   repomysql.NewTaskTimerRepo(),
		SendLog:     repomysql.NewSendLogRepo(),
		BotType:     repomysql.NewBotTypeRepo(),
		AuditLog:    repomysql.NewAuditLogRepo(),
		AlertTicket: repomysql.NewAlertTicketRepo(),
		AgentSess:   repomysql.NewAgentSessionRepo(),
		Inbox:       repomysql.NewInboxRepo(),
		Subscriber:  repomysql.NewSubscriberRepo(),
		ApiKey:      repomysql.NewApiKeyRepo(),
	}
}
