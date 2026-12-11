# octopus

[![ci](https://github.com/yi-nology/octopus/actions/workflows/ci.yml/badge.svg)](https://github.com/yi-nology/octopus/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)

> **📌 继任版本已发布：[octopus-v2](https://github.com/yi-nology/octopus-v2)** —— 以 WASM
> 沙箱插件承载 20 种通道（新增通道零核心改动）、声明式告警路由、agent 通知闭环（IM 指令
> 确认）、收件箱/digest、集成方 API Key。新特性开发集中于 v2；本仓进入维护模式，继续接收
> 安全修复。English: octopus-v2 is the actively developed successor of this project.

消息模板平台 + 消息发送通知平台：管理消息模板、通道配置、定时任务、发送日志，支持 24 种通道类型（Webhook / 邮件 / 飞书 / 企业微信 / 钉钉 / Telegram / Slack / Discord / 微信 ClawBot / OneBot（QQ）/ QQ 官方机器人 / LINE / KOOK / Matrix / Mattermost / Satori / OpenClaw 等），内置 **Prometheus / zeus 任务 / 智能体（zcode、codex、cc 等）三类告警接入**与声明式路由编排。

技术栈：CloudWeGo Hertz · Go · GORM (MySQL/SQLite/PostgreSQL) · Redis · Nacos · Vue 3 + TypeScript（前端构建产物内嵌进二进制，单文件部署）。

## 5 分钟跑通

```bash
make run          # 启动本地服务（sqlite，HTTP :19015 / RPC :19016；开发默认加密密钥仅本地用）
```

打开 `http://localhost:19015`，登录后：

> 前端登录依赖外部认证服务（zeus passport）；只调后端 API 时，本地可直接带
> `X-Auth-User-ID` / `X-Auth-Role-IDs` 调试头（生产必须启用 `zeus.gateway_trust`）。

1. **建投递通道**：「通道管理」→ 新建（如钉钉群机器人，填 access_token）
2. **建消息模板**：「消息模板」→ 新建（Go Template 语法，变量可视化定义）
3. **发送**：模板页「发送到通道」，或直接调 API：

```bash
curl -X POST http://localhost:19015/api/v2/send \
  -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"template_id": 1, "channel_ids": [1], "variables": {"title": "发布", "content": "v1.2.0 已上线"}}'
```

## 告警/智能体接入

建一个 **prometheus / zeus / agent** 类型的接入通道（token 留空自动生成），把接入地址交给上游推送：

```bash
# Alertmanager webhook_configs 指向：
http://<octopus>/api/v2/webhook/alert/<token>

# zeus task 侧把 notify.octopus_url 配为同一形态的地址，任务失败自动回调告警
# 智能体（zcode/cc/codex/kimi/opencode/mimo）经共享 hook 脚本推送任务完成/权限确认事件
```

推送按通道配置的路由规则编排（「编辑通道」→「路由规则」）：匹配（来源/级别/标签/表达式）→ 动作（目标通道/独立模板/订阅人）→ 去重窗口 → 未恢复升级重发；均不命中时回退默认扇出。每条通知同时落**站内收件箱**，可配 digest 定时摘要。

## 常用命令

| 命令 | 说明 |
|---|---|
| `make run` | 本地启动（sqlite，:19015） |
| `make test` / `make vet` | 单测（含鉴权链集成测试）/ 静态检查 |
| `make build` | 前端 + 后端全量构建 |
| `make build-go` | 仅编译后端 |
| `make swagger` | IDL 变更后刷新 OpenAPI 文档（`/docs` 页在线查看） |
| `make smoke` | 冒烟：临时端口起进程探活 + 种子零报错，自动清理 |

配置、鉴权架构（zeus 统一网关）、通道类型清单、发送可靠性（outbox/幂等/降级/限流）、IDL 与 hz 代码生成约定等细节见 [AGENTS.md](AGENTS.md)；API 契约见 `swagger/openapi.yaml`（服务内 `/docs`）。

## 安全

- 不要在 issue / PR / 日志中粘贴真实通道凭证；仓库只保留占位符与本地开发默认值。
- 生产部署必须配置 `OCTOPUS_ENCRYPTION_KEY`、启用 `zeus.gateway_trust`，并把后端 Service 收敛为 ClusterIP（或 NetworkPolicy 只放行网关）。
- 漏洞披露流程见 [SECURITY.md](SECURITY.md)。

## License

MIT，详见 [LICENSE](LICENSE)。
