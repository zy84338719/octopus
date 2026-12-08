#!/usr/bin/env bash
# IDL → swagger/openapi.yaml 生成管线（单工具一步到位）：
#   thrift2openapi（thriftgo 真 parser，oekit/kitex #124）——
#   octopus 形态四件修补已全部收编进工具（#281/#288，本仓两段管线实证）：
#     -envelope-fields  包络字段定制（msg→message + trace_id）
#     -error-responses  统一 400/401 错误响应（免鉴权路由跳过 401）
#     -extra-routes     IDL 外手写路由补录表（script/openapi_extra_routes.yaml）
#     -title/-version/-description/-base-path  info/servers 文案
#   原 script/openapi_post.py 后处理（253 行）已随收编退役。
# 漂移门禁：改 IDL 后重跑本脚本，git diff swagger/openapi.yaml 应为空（逐字节确定）。
#
# thrift2openapi 钉 pseudo-version：新旗标随 kitex v0.10.0 (#281/#288) 落库，
# 嵌套模块 cmd/thrift2openapi 的正式 tag 尚未发出（仍 v0.1.0 无此旗标）；
# 待 v0.2.0+ tag 发布后改回 @v0.2.0 形态。
set -euo pipefail
cd "$(dirname "$0")/.."

go run github.com/oekit/kitex/cmd/thrift2openapi@v0.1.1-0.20261121141228-94972f5f4b14 \
  -idl idl/octopus.thrift \
  -auth bearerAuth \
  -auth-exempt '/api/v2/webhook/alert/{token},/api/v2/task/trigger/{token}' \
  -envelope \
  -envelope-fields "code,message,data,trace_id" \
  -error-responses "400=参数错误 / 无效 token,401=未登录或 token 失效（免 JWT 路由无此响应）" \
  -extra-routes script/openapi_extra_routes.yaml \
  -title "Octopus 消息平台 API" \
  -version 1.0.0 \
  -description "消息模板平台 + 多通道发送通知平台。鉴权两种方式：1. Bearer JWT（管理类接口，经 zeus 统一网关）；2. URL token 凭证（webhook 接入 / 任务触发，免 JWT）。响应统一包络 {code, data, message, trace_id}，code=0 表示成功。对接细节见仓库 AGENTS.md 的 API Overview。" \
  -base-path "/" \
  -o swagger/openapi.yaml

echo "✓ swagger/openapi.yaml"
