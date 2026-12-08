package svc

// 双向机器人管理器装配：企微智能机器人 / 飞书交互机器人 / 微信 ClawBot / Telegram。
// 四个 manager 装配形状相同（启用通道加载 + 自动回复渲染 + 30s Reconcile 巡检），
// 这里用泛型与共享闭包收敛；企微/飞书/Telegram 额外注入 agent 指令确认（P2）。

import (
	"context"
	"fmt"
	"time"

	"github.com/oekit/concurrency/loop"
	"github.com/oekit/redisx"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/engine"
	"github.com/zy84338719/octopus/internal/engine/feishubot"
	wecombot "github.com/zy84338719/octopus/internal/engine/wecombot"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	"github.com/zy84338719/octopus/internal/service/agentcmd"
	"github.com/zy84338719/octopus/pkg/telegram"
	"github.com/zy84338719/octopus/pkg/weixinclaw"
)

// botReconcileInterval 长连接巡检周期：加载新启用通道、关停已停用通道
const botReconcileInterval = 30 * time.Second

// setupBotManagers 装配全部双向机器人管理器（依赖 repository.Default 与 infra.Redis 已就绪）
func setupBotManagers() {
	setupWecomBot()
	setupFeishuBot()
	setupWeixinClaw()
	setupTelegram()

	// IM 侧 agent 会话指令确认（P2）：双向机器人群里收到 ok/deny/done <会话ID> 时更新会话状态。
	// 带超时——handler 在各 bot 收消息循环内同步调用，DB 卡住不能拖死长轮询
	agentCmdHandler := func(channelID uint, from, chatID, text string) (bool, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// channelID = 收到指令的机器人通道；agentcmd 校验该会话确实通知过它，
		// 防止别的 bot 群用顺序 ID 确认/拒绝他人会话。
		return agentcmd.HandleInChannel(ctx, repository.Default, channelID, from, text)
	}
	wecombot.DefaultManager.SetCommandHandler(agentCmdHandler)
	feishubot.DefaultManager.SetCommandHandler(agentCmdHandler)
	telegram.DefaultManager.SetCommandHandler(agentCmdHandler)
}

// loadBotSpecs 从 DB 加载某通道类型的启用通道，解密后映射为 bot manager 的 Spec。
// toSpec 返回 ok=false 表示该通道配置不完整，跳过。
func loadBotSpecs[T any](ctx context.Context, channelType string, toSpec func(ch *models.Channel, cfg *models.ChannelConfig) (T, bool)) ([]T, error) {
	channels, err := repository.Default.Channel.FindByType(ctx, channelType)
	if err != nil {
		return nil, err
	}
	specs := make([]T, 0, len(channels))
	for _, ch := range channels {
		if ch.Status != 1 {
			continue
		}
		_ = ch.DecryptSensitive()
		cfg, err := ch.ParseConfig()
		if err != nil {
			continue
		}
		if spec, ok := toSpec(ch, cfg); ok {
			specs = append(specs, spec)
		}
	}
	return specs, nil
}

// renderReplyTemplate 机器人自动回复渲染：按模板 ID 查模板并渲染（四个 manager 共用）
func renderReplyTemplate(templateId uint, vars map[string]string) (string, error) {
	tmpl, err := repository.Default.MsgTemplate.FindById(context.Background(), templateId)
	if err != nil || tmpl == nil {
		return "", fmt.Errorf("reply template %d not found", templateId)
	}
	return engine.NewTemplateRenderer().Render(tmpl.TemplateContent, vars)
}

// startReconcileLoop 启动 manager 的周期巡检循环（常驻直至停机：ctx 取消后在飞轮次跑完即退出）。
//
// 循环语义收编 loop.Run 的 IntervalAfterCompletion 模式（concurrency#140 落地，
// v0.25.0）：reconcile 完成（含单轮 panic 收编）后再等 Interval——此前 Supervise
// 形态 fn 永不返 error，重启/退避语义闲置，手搓的 runReconcileRound「fn + timer
// select」样板下线（巡检循环死亡=新 bot 永不启动/botrun 僵尸检测失效的防护
// 由库 RunSafe 收编承载，语义不变）。
func startReconcileLoop(reconcile func(ctx context.Context)) {
	ctx, cancel := context.WithCancel(context.Background())
	l := loop.Run(ctx, loop.Config{
		Interval:     botReconcileInterval,
		IntervalMode: loop.IntervalAfterCompletion,
		Name:         "octopus-bot-reconcile",
	}, func(c context.Context) { reconcile(c) })
	botLoops = append(botLoops, botLoopHandle{cancel: cancel, done: l.Done()})
}

type botLoopHandle struct {
	cancel context.CancelFunc
	done   <-chan struct{}
}

// botLoops 收集全部巡检循环句柄，供停机等待（只在装配期写入，读取在停机期，无并发写）
var botLoops []botLoopHandle

// StopBotLoops 停机钩子：取消全部巡检循环并等待当前轮次退出
func StopBotLoops(ctx context.Context) {
	for _, h := range botLoops {
		h.cancel()
	}
	for _, h := range botLoops {
		select {
		case <-h.done:
		case <-ctx.Done():
			return
		}
	}
}

// setupWecomBot 企业微信智能机器人（wecom_bot 通道）WS 长连接管理器
func setupWecomBot() {
	wecombot.DefaultManager.LoadChannels = func(ctx context.Context) ([]wecombot.Spec, error) {
		return loadBotSpecs(ctx, "wecom_bot", func(ch *models.Channel, cfg *models.ChannelConfig) (wecombot.Spec, bool) {
			if cfg.BotID == "" || cfg.BotSecret == "" {
				return wecombot.Spec{}, false
			}
			return wecombot.Spec{
				ID: ch.ID, BotID: cfg.BotID, Secret: cfg.BotSecret,
				ReplyTemplateID: cfg.ReplyTemplateID,
			}, true
		})
	}
	wecombot.DefaultManager.SetReplyRenderer(renderReplyTemplate)
	startReconcileLoop(wecombot.DefaultManager.Reconcile)
}

// setupFeishuBot 飞书交互机器人（feishu_app 通道）WS 长连接管理器
func setupFeishuBot() {
	feishubot.DefaultManager.LoadChannels = func(ctx context.Context) ([]feishubot.Spec, error) {
		return loadBotSpecs(ctx, "feishu_app", func(ch *models.Channel, cfg *models.ChannelConfig) (feishubot.Spec, bool) {
			if cfg.AppId == "" || cfg.AppSecret == "" {
				return feishubot.Spec{}, false
			}
			return feishubot.Spec{
				ID: ch.ID, AppID: cfg.AppId, AppSecret: cfg.AppSecret,
				ReplyTemplateID: cfg.ReplyTemplateID,
			}, true
		})
	}
	feishubot.DefaultManager.SetReplyRenderer(renderReplyTemplate)
	startReconcileLoop(feishubot.DefaultManager.Reconcile)
}

// setupWeixinClaw 微信 ClawBot（iLink）长轮询管理器 + 出站发送函数注入
func setupWeixinClaw() {
	if infra.Redis != nil {
		weixinclaw.DefaultManager.CursorStore = RedisCursorStore{R: infra.Redis}
	}
	weixinclaw.DefaultManager.LoadChannels = func(ctx context.Context) ([]weixinclaw.ChannelSpec, error) {
		return loadBotSpecs(ctx, "weixin_claw", func(ch *models.Channel, cfg *models.ChannelConfig) (weixinclaw.ChannelSpec, bool) {
			if cfg.BotToken == "" {
				return weixinclaw.ChannelSpec{}, false
			}
			return weixinclaw.ChannelSpec{
				ID: ch.ID, BotToken: cfg.BotToken,
				ReplyTemplateID: cfg.ReplyTemplateID,
			}, true
		})
	}
	weixinclaw.DefaultManager.SetReplyRenderer(renderReplyTemplate)
	adapter.SetWeixinClawSender(func(ctx context.Context, botToken, toUserID, text string) error {
		return weixinclaw.DefaultManager.SendTo(ctx, botToken, toUserID, text)
	})
	startReconcileLoop(weixinclaw.DefaultManager.Reconcile)
}

// setupTelegram Telegram Bot 长轮询管理器（仅启用接收的通道）
func setupTelegram() {
	if infra.Redis != nil {
		telegram.DefaultManager.OffsetStore = TelegramOffsetStore{R: infra.Redis}
	}
	telegram.DefaultManager.LoadChannels = func(ctx context.Context) ([]telegram.ChannelSpec, error) {
		return loadBotSpecs(ctx, "telegram", func(ch *models.Channel, cfg *models.ChannelConfig) (telegram.ChannelSpec, bool) {
			if cfg.BotToken == "" {
				return telegram.ChannelSpec{}, false
			}
			chatID, _ := telegram.ParseChatID(cfg.ChatId)
			return telegram.ChannelSpec{
				ID:              ch.ID,
				BotToken:        cfg.BotToken,
				ChatID:          chatID,
				ParseMode:       cfg.ParseMode,
				ReplyTemplateID: cfg.ReplyTemplateID,
				ReceiveEnabled:  cfg.ReceiveEnabled,
			}, true
		})
	}
	telegram.DefaultManager.SetReplyRenderer(renderReplyTemplate)
	startReconcileLoop(telegram.DefaultManager.Reconcile)
}

// RedisCursorStore getupdates 游标的 Redis 持久化（防重启后重放近期消息）
type RedisCursorStore struct {
	R *redisx.Client
}

func (s RedisCursorStore) Load(channelID uint) (string, bool) {
	if s.R == nil {
		return "", false
	}
	v, err := s.R.Get(context.Background(), fmt.Sprintf("weixinclaw:cursor:%d", channelID)).Result()
	if err != nil || v == "" {
		return "", false
	}
	return v, true
}

func (s RedisCursorStore) Save(channelID uint, cursor string) {
	if s.R == nil {
		return
	}
	_ = s.R.Set(context.Background(), fmt.Sprintf("weixinclaw:cursor:%d", channelID), cursor, 7*24*time.Hour)
}

// TelegramOffsetStore Telegram getUpdates offset 的 Redis 持久化
type TelegramOffsetStore struct {
	R *redisx.Client
}

func (s TelegramOffsetStore) Load(channelID uint) (int64, bool) {
	if s.R == nil {
		return 0, false
	}
	v, err := s.R.Get(context.Background(), fmt.Sprintf("telegram:offset:%d", channelID)).Result()
	if err != nil || v == "" {
		return 0, false
	}
	var n int64
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return 0, false
	}
	return n, true
}

func (s TelegramOffsetStore) Save(channelID uint, offset int64) {
	if s.R == nil {
		return
	}
	_ = s.R.Set(context.Background(), fmt.Sprintf("telegram:offset:%d", channelID), fmt.Sprintf("%d", offset), 7*24*time.Hour)
}
