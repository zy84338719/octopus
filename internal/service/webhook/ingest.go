package webhook

// 入向接入解析层：token 定位通道 + 三类 payload（prometheus/grafana、zeus、agent）
// 解析为统一中间结构 ingestParseResult，供路由管线消费。

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/oekit/pkg/cache"
	"github.com/oekit/pkg/encoding"

	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
)

// ingestCacheEntry 缓存的接入通道快照（解密与配置解析已就绪）
type ingestCacheEntry struct {
	ch  *models.Channel
	cfg *models.ChannelConfig
}

// ingestCacheTTL 接入通道快照缓存有效期：告警推送每条都要按 token 定位通道
// （3 类通道全查 + 逐个解密 + 解析配置），缓存期内免 DB。
// 路由配置/目标通道变更最迟 TTL 后生效，对告警路由可接受；测试用 InvalidateIngestSnapshot 失效。
const ingestCacheTTL = 30 * time.Second

// ingestSnapshotKey 快照缓存单键（全量列表缓存，非按 token 分键）
const ingestSnapshotKey = "ingest-channels"

// errIngestRepoNotReady source 在 repo 注入前被触发（loadIngestChannels 首行先 Store，正常不可达）
var errIngestRepoNotReady = errors.New("ingest repo not ready")

// ingestRepo 当前仓储容器：source 构造期无法捕获（仓库在 svc 装配期才就绪、测试各自建仓），
// 由 loadIngestChannels 每次调用注入（生产环境为常量，原子写开销可忽略）
var ingestRepo atomic.Pointer[repository.RepoContainer]

// ingestSnapshot 接入通道快照（pkg/cache v0.14 收编，pkg#11 落地恢复 data#4 语义）：
// 30s TTL；DB 故障 fail-open 返回旧快照（StaleIfError——过期真值保留在表内可反复兜底，
// OnStale 打告警日志）；过期瞬间突发推送经 SingleFlightCache 合并为一次回源
var ingestSnapshot = cache.NewSingleFlightCache(cache.NewLocalCache[[]ingestCacheEntry](
	cache.LocalConfig[[]ingestCacheEntry]{
		TTL: ingestCacheTTL,
		SourceWithTTL: func(ctx context.Context, _ string) (*[]ingestCacheEntry, time.Duration, error) {
			repo := ingestRepo.Load()
			if repo == nil {
				return nil, 0, errIngestRepoNotReady
			}
			// 非 nil 空 slice：空列表是合法真值按 TTL 缓存；nil 会写 null marker（语义不符）
			entries := []ingestCacheEntry{}
			for _, channelType := range ingestChannelTypes {
				channels, err := repo.Channel.FindByType(ctx, channelType)
				if err != nil {
					return nil, 0, err
				}
				for _, ch := range channels {
					if ch.Status != 1 {
						continue
					}
					cfg, err := ch.ParseConfig()
					if err != nil || cfg.Token == "" {
						continue
					}
					entries = append(entries, ingestCacheEntry{ch: ch, cfg: cfg})
				}
			}
			return &entries, ingestCacheTTL, nil
		},
		StaleIfError: true,
		OnStale: func(ctx context.Context, _ string, _ *[]ingestCacheEntry) {
			log.CtxWarnf(ctx, "[AlertChannel] load ingest channels failed, serving stale snapshot")
		},
	},
))

// InvalidateIngestSnapshot 失效接入通道快照：通道增删改后调用，新建/改 token 立即可用
// （否则新通道最长 30s 内按 token 定位不到——create 后立刻测试推送会吃「invalid token」）。
func InvalidateIngestSnapshot() {
	_ = ingestSnapshot.Del(context.Background(), ingestSnapshotKey)
}

// loadIngestChannels 取全部启用的接入通道快照（缓存命中免 DB；DB 故障时回退旧快照）
func loadIngestChannels(ctx context.Context, repo *repository.RepoContainer) []ingestCacheEntry {
	ingestRepo.Store(repo)
	entries, err := ingestSnapshot.GetOrLoad(ctx, ingestSnapshotKey)
	if err != nil {
		log.CtxWarnf(ctx, "[AlertChannel] load ingest channels failed: %v", err)
		return nil // 首拉失败无旧快照：返回空列表拒绝定位，与原实现一致
	}
	if entries == nil {
		return nil
	}
	return *entries
}

// ingestChannelTypes 入向接入通道类型：均通过 POST /api/v2/webhook/alert/{token} 接收推送
var ingestChannelTypes = []string{"prometheus", "zeus", "agent"}

// ingestParseResult 三类入向 payload 解析后的统一中间结构
type ingestParseResult struct {
	source      string            // prometheus / grafana / zeus / agent
	vars        map[string]string // 模板变量
	defaultTmpl string            // 内置默认模板
	ruleCtx     *RuleContext      // 规则匹配上下文
	resolvedFps []string          // prometheus resolved payload 指纹（恢复关单用）
	defaultFp   string            // 默认指纹（无 dedup.group_by 时建单用）
	inboxRef    string            // 收件箱来源引用（agent=sessionId，告警=指纹，zeus=任务标识）
	agent       *AgentNotifyPayload
	agentMsg    *AgentMessage
}

// parseIngest 按通道类型解析 payload 为统一中间结构
func (s *WebhookService) parseIngest(ctx context.Context, ch *models.Channel, cfg *models.ChannelConfig, raw []byte) (*ingestParseResult, string) {
	switch ch.Type {
	case "zeus":
		return parseZeusIngest(raw)
	case "agent":
		return parseAgentIngest(raw)
	default:
		return parseAlertIngest(raw)
	}
}

// parseZeusIngest 解析 zeus task 失败通知 payload
func parseZeusIngest(raw []byte) (*ingestParseResult, string) {
	var payload ZeusTaskPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, "invalid JSON payload"
	}
	if payload.Source != "zeus-task" && payload.Event != "task_failed" && payload.Event != "task_trigger_failed" {
		return nil, "not a zeus task payload"
	}
	zeusMsg := ParseZeusPayload(&payload)
	vars := zeusMsg.ToVariables()
	return &ingestParseResult{
		source:      "zeus",
		vars:        vars,
		defaultTmpl: GetDefaultTemplate(zeusMsg.Source),
		ruleCtx: &RuleContext{
			Source: "zeus",
			Status: "firing",
			Event:  payload.Event,
			Labels: map[string]string{"taskId": vars["taskId"], "taskName": vars["taskName"]},
			Vars:   vars,
		},
		defaultFp: "zeus:" + vars["taskId"] + ":" + payload.Event,
		inboxRef:  vars["taskId"],
	}, ""
}

// parseAgentIngest 解析智能体平台通知 payload
func parseAgentIngest(raw []byte) (*ingestParseResult, string) {
	var payload AgentNotifyPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, "invalid JSON payload"
	}
	if !payload.IsAgentNotifyPayload() {
		return nil, "not an agent notify payload"
	}
	agentMsg := ParseAgentPayload(&payload)
	vars := agentMsg.ToVariables()
	fp := "agent:" + payload.Agent + ":" + payload.Event
	if payload.SessionID != "" {
		fp += ":" + payload.SessionID
	}
	return &ingestParseResult{
		source:      "agent",
		vars:        vars,
		defaultTmpl: GetDefaultTemplate("agent"),
		ruleCtx: &RuleContext{
			Source:   "agent",
			Status:   "firing",
			Agent:    payload.Agent,
			Event:    agentMsg.Event,
			Priority: agentMsg.Priority,
			Labels:   payload.Extra,
			Vars:     vars,
		},
		defaultFp: fp,
		inboxRef:  payload.SessionID,
		agent:     &payload,
		agentMsg:  agentMsg,
	}, ""
}

// parseAlertIngest 解析 Prometheus/Grafana 告警 payload（默认分支：未知来源按 Alertmanager 语义处理）
func parseAlertIngest(raw []byte) (*ingestParseResult, string) {
	var payload WebhookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, "invalid JSON payload"
	}
	alertMsg := ParseWebhookPayload(&payload)
	vars := alertMsg.ToVariables()
	source := alertMsg.Source
	if source != "prometheus" && source != "grafana" {
		source = "prometheus" // 未知版本按 Alertmanager 语义处理
	}

	fp := alertFingerprint(&payload)
	resolvedFps := collectResolvedFingerprints(&payload, fp)

	return &ingestParseResult{
		source:      source,
		vars:        vars,
		defaultTmpl: GetDefaultTemplate(source),
		ruleCtx: &RuleContext{
			Source:   source,
			Severity: alertMsg.Severity,
			Status:   alertMsg.Status,
			Labels:   alertMsg.FirstLabels,
			Vars:     vars,
		},
		resolvedFps: resolvedFps,
		defaultFp:   fp,
		inboxRef:    fp,
	}, ""
}

// alertFingerprint 默认指纹：首条告警 Fingerprint 字段优先，
// 回退 alertname|instance 哈希，再回退 groupKey
func alertFingerprint(payload *WebhookPayload) string {
	if len(payload.Alerts) > 0 {
		if fp := payload.Alerts[0].Fingerprint; fp != "" {
			return fp
		}
		name, inst := payload.Alerts[0].Labels["alertname"], payload.Alerts[0].Labels["instance"]
		if name != "" || inst != "" {
			return encoding.Sha256(name + "|" + inst)[:32]
		}
	}
	return "group:" + payload.GetGroupKey()
}

// collectResolvedFingerprints resolved 载荷：收集全部告警指纹用于关单（空则回退默认指纹）
func collectResolvedFingerprints(payload *WebhookPayload, defaultFp string) []string {
	if payload.GetStatus() != "resolved" {
		return nil
	}
	var fps []string
	for _, a := range payload.Alerts {
		if a.Fingerprint != "" {
			fps = append(fps, a.Fingerprint)
		}
	}
	if len(fps) == 0 {
		fps = []string{defaultFp}
	}
	return fps
}

// findIngestChannelByToken 在全部入向接入通道（prometheus/zeus）中按 token 匹配（常数时间比较）。
// token 是 URL 路径凭证（等同钉钉机器人 access_token），明文存储、不明文外泄。
func findIngestChannelByToken(ctx context.Context, repo *repository.RepoContainer, token string) (*models.Channel, *models.ChannelConfig, error) {
	if token == "" {
		return nil, nil, nil
	}
	for _, e := range loadIngestChannels(ctx, repo) {
		// 常数时间比较防时序侧信道（token 是 URL 路径凭证，等同钉钉机器人 access_token）
		if subtle.ConstantTimeCompare([]byte(e.cfg.Token), []byte(token)) == 1 {
			return e.ch, e.cfg, nil
		}
	}
	return nil, nil, nil
}
