package channel

// 通道连接测试：每种通道类型的测试口径由对应适配器的 TestConfig 自持（adapter.ConfigTester），
// 本层只负责 scope 校验、配置解密与接入通道的目标通道校验（需查库，留在 service 层）。

import (
	"context"
	"fmt"

	"github.com/zy84338719/octopus/internal/adapter"
	"github.com/zy84338719/octopus/internal/models"
)

// Test 测试通道配置：接入通道校验目标投递通道有效性；其余委托适配器 ConfigTester
func (s *ChannelService) Test(ctx context.Context, id uint, uid, role string) (bool, string, error) {
	ch, err := s.repo.Channel.FindByIdAndScope(ctx, id, uid, role)
	if err != nil {
		return false, "", err
	}
	if ch == nil {
		return false, "", ErrChannelNotFound
	}

	// 解密配置用于测试
	_ = ch.DecryptSensitive()
	cfg, err := ch.ParseConfig()
	if err != nil {
		return false, "通道配置解析失败: " + err.Error(), nil
	}

	if isIngestChannelType(ch.Type) {
		return s.testIngestChannel(ctx, cfg)
	}

	if adp, ok := adapter.GetChannelAdapter(ch.Type); ok {
		if tester, ok := adp.(adapter.ConfigTester); ok {
			ok, msg := tester.TestConfig(cfg)
			return ok, msg, nil
		}
	}
	return false, "该通道类型暂不支持连接测试", nil
}

// testIngestChannel 接入通道（prometheus/zeus/agent）：校验 token 与目标投递通道有效性
func (s *ChannelService) testIngestChannel(ctx context.Context, cfg *models.ChannelConfig) (bool, string, error) {
	if cfg.Token == "" {
		return false, "接入 Token 为空", nil
	}
	if len(cfg.TargetChannelIds) == 0 {
		return false, "未配置目标投递通道", nil
	}
	valid := 0
	for _, id := range cfg.TargetChannelIds {
		target, err := s.repo.Channel.FindById(ctx, id)
		if err != nil {
			return false, "", err
		}
		if target != nil && !isIngestChannelType(target.Type) {
			valid++
		}
	}
	if valid == 0 {
		return false, "目标投递通道均已失效", nil
	}
	return true, fmt.Sprintf("接入地址: POST /api/v2/webhook/alert/%s （%d 个目标通道可用）", cfg.Token, valid), nil
}
