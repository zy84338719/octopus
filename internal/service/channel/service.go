package channel

import (
	"context"
	"encoding/json"
	"fmt"

	channelmodel "github.com/zy84338719/octopus/biz/model/octopus_channel"
	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
	"github.com/zy84338719/octopus/internal/repository"
	webhooksvc "github.com/zy84338719/octopus/internal/service/webhook"
	"github.com/zy84338719/octopus/pkg"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

var (
	ErrChannelNameDuplicate = pkg.NewBadRequest("通道名称已存在")
	ErrInvalidChannelType   = pkg.NewBadRequest("不支持的通道类型")
	ErrInvalidChannelConfig = pkg.NewBadRequest("通道配置格式错误")
	ErrChannelNotFound      = pkg.NewNotFound("通道不存在")
	ErrChannelInUse         = pkg.NewBadRequest("通道被任务引用，无法删除")
)

type ChannelService struct {
	repo *repository.RepoContainer
}

func NewChannelService() *ChannelService {
	return &ChannelService{repo: repository.Default}
}

func (s *ChannelService) Create(ctx context.Context, req *channelmodel.ChannelCreateReq, uid, role string) (*models.Channel, error) {
	name := req.GetName()
	if name == "" {
		return nil, pkg.NewBadRequest("通道名称不能为空")
	}
	channelType := req.GetType()
	if channelType == "" {
		return nil, pkg.NewBadRequest("通道类型不能为空")
	}
	if _, ok := ValidChannelTypes[channelType]; !ok {
		return nil, ErrInvalidChannelType
	}
	config := req.GetConfig()
	if config == "" {
		return nil, pkg.NewBadRequest("通道配置不能为空")
	}

	// 验证 config 是合法 JSON
	var cfgMap map[string]interface{}
	if err := json.Unmarshal([]byte(config), &cfgMap); err != nil {
		return nil, ErrInvalidChannelConfig
	}

	// 接入通道（prometheus/zeus）：token 留空时自动生成
	if isIngestChannelType(channelType) {
		if token, _ := cfgMap["token"].(string); token == "" {
			cfgMap["token"] = pkg.RandomToken()
			b, _ := json.Marshal(cfgMap)
			config = string(b)
		}
	}

	// 通过适配器校验配置完整性（仅对已注册适配器的类型）
	if err := validateChannelConfig(channelType, cfgMap); err != nil {
		return nil, pkg.NewBadRequest(err.Error())
	}

	// 接入通道的目标投递通道必须存在且不能是接入通道自身类型；所有被引用通道
	// （target/fallback/routing actions/escalate）都必须在该用户 scope 内，防止
	// 普通用户把自己的接入通道当跳板向他人通道投递。
	if isIngestChannelType(channelType) {
		if err := s.validateTargetChannels(ctx, cfgMap, uid, role); err != nil {
			return nil, err
		}
		if err := ValidateRoutingRules(cfgMap); err != nil {
			return nil, pkg.NewBadRequest("路由规则不合法: " + err.Error())
		}
	}
	if err := s.validateReferencedChannels(ctx, cfgMap, uid, role); err != nil {
		return nil, err
	}

	ch := &models.Channel{
		Name:        name,
		Type:        channelType,
		Description: req.GetDescription(),
		Config:      config,
		Status:      1,
		IsDefault:   false,
		Uid:         uid,
	}

	if req.IsSetRefId() {
		refId := uint(req.GetRefId())
		ch.RefId = &refId
	}
	if req.IsSetStatus() {
		ch.Status = uint(req.GetStatus())
	}

	if n, err := s.repo.Channel.CountByName(ctx, ch.Name, 0); err == nil && n > 0 {
		return nil, ErrChannelNameDuplicate
	}

	// 加密敏感字段
	if err := ch.EncryptSensitive(); err != nil {
		return nil, pkg.NewInternalError(err)
	}

	if err := s.repo.Channel.Create(ctx, ch); err != nil {
		return nil, err
	}
	// 接入通道快照即时生效（token 定位不等 30s TTL）
	webhooksvc.InvalidateIngestSnapshot()

	// 返回前解密并掩码
	_ = ch.DecryptSensitive()
	_ = ch.MaskSensitive()
	return ch, nil
}

func (s *ChannelService) Update(ctx context.Context, req *channelmodel.ChannelUpdateReq, uid, role string) (*models.Channel, error) {
	ch, err := s.repo.Channel.FindByIdAndScope(ctx, uint(req.ID), uid, role)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, ErrChannelNotFound
	}

	if req.IsSetName() {
		if n, err := s.repo.Channel.CountByName(ctx, req.GetName(), uint(req.ID)); err == nil && n > 0 {
			return nil, ErrChannelNameDuplicate
		}
		ch.Name = req.GetName()
	}
	if req.IsSetDescription() {
		ch.Description = req.GetDescription()
	}
	if req.IsSetStatus() {
		ch.Status = uint(req.GetStatus())
	}
	if req.IsSetConfig() {
		configVal := req.GetConfig()
		// 验证 config 是合法 JSON
		var cfgMap map[string]interface{}
		if err := json.Unmarshal([]byte(configVal), &cfgMap); err != nil {
			return nil, ErrInvalidChannelConfig
		}

		// 合并掩码字段：前端回传的脱敏值（含 "****"）替换为已保存的真实值。
		// 库里存的是密文，必须在副本上先解密再合并，否则会把密文再加密一层（双重加密损坏凭证）
		existingPlain := &models.Channel{Type: ch.Type, Config: ch.Config}
		_ = existingPlain.DecryptSensitive()
		existingCfg, _ := existingPlain.ParseConfig()
		newCh := &models.Channel{Type: ch.Type, Config: configVal}
		newCfg, _ := newCh.ParseConfig()
		if existingCfg != nil && newCfg != nil {
			newCfg.MergeMasked(existingCfg, ch.Type)
			if merged, err := json.Marshal(newCfg); err == nil {
				configVal = string(merged)
				_ = json.Unmarshal([]byte(configVal), &cfgMap)
			}
		}

		// 通过适配器校验配置完整性（仅对已注册适配器的类型）
		if err := validateChannelConfig(ch.Type, cfgMap); err != nil {
			return nil, pkg.NewBadRequest(err.Error())
		}

		if isIngestChannelType(ch.Type) {
			if err := s.validateTargetChannels(ctx, cfgMap, uid, role); err != nil {
				return nil, err
			}
			if err := ValidateRoutingRules(cfgMap); err != nil {
				return nil, pkg.NewBadRequest("路由规则不合法: " + err.Error())
			}
		}
		if err := s.validateReferencedChannels(ctx, cfgMap, uid, role); err != nil {
			return nil, err
		}

		ch.Config = configVal
		if err := ch.EncryptSensitive(); err != nil {
			return nil, pkg.NewInternalError(err)
		}
	}

	if err := s.repo.Channel.Update(ctx, ch); err != nil {
		return nil, err
	}
	// token/路由配置变更即时生效
	webhooksvc.InvalidateIngestSnapshot()

	_ = ch.DecryptSensitive()
	_ = ch.MaskSensitive()
	return ch, nil
}

func (s *ChannelService) Delete(ctx context.Context, id uint, uid, role string) error {
	ch, err := s.repo.Channel.FindByIdAndScope(ctx, id, uid, role)
	if err != nil {
		return err
	}
	if ch == nil {
		return ErrChannelNotFound
	}

	count, err := s.repo.TaskTimer.CountByChannelId(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrChannelInUse
	}

	if err := s.repo.Channel.Delete(ctx, id); err != nil {
		return err
	}
	webhooksvc.InvalidateIngestSnapshot()
	return nil
}

func (s *ChannelService) List(ctx context.Context, channelType string, page, pageSize int, uid, role string) ([]*models.Channel, int64, error) {
	page, pageSize = pkg.NormalizePage(page, pageSize, 20, 200)

	// admin 可以看所有，非 admin 按 scope 过滤
	if role == "admin" {
		channels, total, err := s.repo.Channel.List(ctx, channelType, page, pageSize)
		if err != nil {
			return nil, 0, err
		}
		maskChannels(channels)
		return channels, total, nil
	}

	// 非 admin 使用 scope 查询（不支持分页，直接返回全部）
	channels, err := s.repo.Channel.ListByScope(ctx, uid, role, channelType)
	if err != nil {
		return nil, 0, err
	}
	maskChannels(channels)
	return channels, int64(len(channels)), nil
}

// maskChannels 列表返回前解密并掩码敏感字段（与 Detail 保持一致）。
// 直接返回密文会导致前端回传后二次加密，损坏凭证
func maskChannels(channels []*models.Channel) {
	for _, ch := range channels {
		_ = ch.DecryptSensitive()
		_ = ch.MaskSensitive()
	}
}

func validateChannelConfig(channelType string, cfgMap map[string]interface{}) error {
	adp, ok := adapter.GetChannelAdapter(channelType)
	if !ok {
		return nil // 未注册适配器的类型（如 sms）跳过校验
	}
	return adp.ValidateConfig(cfgMap)
}

// validateTargetChannels 校验接入通道的目标投递通道存在、在用户 scope 内且不是接入通道
func (s *ChannelService) validateTargetChannels(ctx context.Context, cfgMap map[string]interface{}, uid, role string) error {
	raw, ok := cfgMap["target_channel_ids"].([]interface{})
	if !ok || len(raw) == 0 {
		return pkg.NewBadRequest("目标投递通道不能为空")
	}
	for _, item := range raw {
		idFloat, ok := item.(float64)
		if !ok || idFloat <= 0 {
			return pkg.NewBadRequest("目标投递通道 ID 无效")
		}
		target, err := s.repo.Channel.FindByIdAndScope(ctx, uint(idFloat), uid, role)
		if err != nil {
			return err
		}
		if target == nil {
			return pkg.NewBadRequest(fmt.Sprintf("目标通道 %d 不存在或无权使用", int(idFloat)))
		}
		if isIngestChannelType(target.Type) {
			return pkg.NewBadRequest(fmt.Sprintf("目标通道 %d 是告警接入通道，不能作为投递目标", int(idFloat)))
		}
	}
	return nil
}

// validateReferencedChannels 校验 config 内其它通道引用（fallback / agent 升级 /
// 路由规则 actions+escalate）都在当前用户 scope 内。投递链路按 admin 身份读取
// 目标通道（系统投递语义），保存期不校验 scope 就等于允许普通用户向他人通道
// 投递任意内容。
func (s *ChannelService) validateReferencedChannels(ctx context.Context, cfgMap map[string]interface{}, uid, role string) error {
	b, err := json.Marshal(cfgMap)
	if err != nil {
		return nil
	}
	var cfg channelcfg.ChannelConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil // 配置结构非法交由适配器校验报错
	}
	type ref struct {
		id    uint
		where string
	}
	// 模板引用同样按 scope 校验（内置模板可读）：防止普通用户把他人模板
	// 挂到自己的接入通道上，借投递链路把内容渲染出来。
	tmplRefs := make([]ref, 0, 2+len(cfg.RoutingRules))
	if cfg.MsgTemplateId > 0 {
		tmplRefs = append(tmplRefs, ref{cfg.MsgTemplateId, "msg_template_id"})
	}
	if cfg.ReplyTemplateID > 0 {
		tmplRefs = append(tmplRefs, ref{cfg.ReplyTemplateID, "reply_template_id"})
	}
	for i, rule := range cfg.RoutingRules {
		for j, action := range rule.Actions {
			if action.TemplateId > 0 {
				tmplRefs = append(tmplRefs, ref{action.TemplateId,
					fmt.Sprintf("routing_rules[%d].actions[%d].template_id", i, j)})
			}
		}
	}
	for _, r := range tmplRefs {
		tmpl, err := s.repo.MsgTemplate.FindByIdAndScopeOrBuiltin(ctx, r.id, uid, role)
		if err != nil {
			return err
		}
		if tmpl == nil {
			return pkg.NewBadRequest(fmt.Sprintf("%s 引用模板 %d 不存在或无权使用", r.where, r.id))
		}
	}
	refs := make([]ref, 0, len(cfg.FallbackChannelIds)+len(cfg.EscalateChannels))
	for _, id := range cfg.FallbackChannelIds {
		refs = append(refs, ref{id, "fallback_channel_ids"})
	}
	for _, id := range cfg.EscalateChannels {
		refs = append(refs, ref{id, "escalate_channels"})
	}
	for i, rule := range cfg.RoutingRules {
		for j, action := range rule.Actions {
			for _, id := range action.Channels {
				refs = append(refs, ref{id, fmt.Sprintf("routing_rules[%d].actions[%d].channels", i, j)})
			}
		}
		if rule.Escalate != nil {
			for _, id := range rule.Escalate.Channels {
				refs = append(refs, ref{id, fmt.Sprintf("routing_rules[%d].escalate.channels", i)})
			}
		}
	}
	for _, r := range refs {
		if r.id == 0 {
			return pkg.NewBadRequest(r.where + " 含无效通道 ID 0")
		}
		target, err := s.repo.Channel.FindByIdAndScope(ctx, r.id, uid, role)
		if err != nil {
			return err
		}
		if target == nil {
			return pkg.NewBadRequest(fmt.Sprintf("%s 引用通道 %d 不存在或无权使用", r.where, r.id))
		}
		if isIngestChannelType(target.Type) {
			return pkg.NewBadRequest(fmt.Sprintf("%s 引用通道 %d 是接入通道，不能作为投递目标", r.where, r.id))
		}
	}
	return nil
}

// ValidateRoutingRules 校验接入通道 config 中的 routing_rules 结构完整性。
// 必须在保存时拦截：坏规则会让通道 ParseConfig 失败，接入推送在 token 匹配阶段被跳过，
// 表现为整条接入通道静默失联。
func ValidateRoutingRules(cfgMap map[string]interface{}) error {
	raw, ok := cfgMap["routing_rules"]
	if !ok || raw == nil {
		return nil
	}
	buf, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("routing_rules 序列化失败: %w", err)
	}
	var rules []models.RoutingRule
	if err := json.Unmarshal(buf, &rules); err != nil {
		return fmt.Errorf("routing_rules 解析失败: %w", err)
	}
	for i, r := range rules {
		where := fmt.Sprintf("rules[%d]", i)
		if r.Name != "" {
			where += fmt.Sprintf("(%s)", r.Name)
		}
		if len(r.Actions) == 0 {
			return fmt.Errorf("%s 至少需要一个动作", where)
		}
		// 表达式保存期编译检查：坏 expr 运行期只会静默不命中（路由丢失无告警）
		if err := webhooksvc.ValidateExpr(r.Match.Expr); err != nil {
			return fmt.Errorf("%s match: %w", where, err)
		}
		for j, s := range r.Silence {
			if err := webhooksvc.ValidateExpr(s.Expr); err != nil {
				return fmt.Errorf("%s silence[%d]: %w", where, j, err)
			}
		}
		for j, a := range r.Actions {
			if len(a.Channels) == 0 && len(a.Subscribers) == 0 {
				return fmt.Errorf("%s actions[%d] 需要目标通道或订阅人", where, j)
			}
			if err := webhooksvc.ValidateExpr(a.If); err != nil {
				return fmt.Errorf("%s actions[%d]: %w", where, j, err)
			}
		}
		if r.Dedup != nil && r.Dedup.WindowSeconds <= 0 {
			return fmt.Errorf("%s dedup.window_seconds 必须大于 0", where)
		}
		if r.Escalate != nil && (r.Escalate.AfterMinutes <= 0 || len(r.Escalate.Channels) == 0) {
			return fmt.Errorf("%s escalate 需要正的 after_minutes 和升级通道", where)
		}
	}
	return nil
}
