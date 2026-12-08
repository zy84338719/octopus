#!/bin/bash
# 智能体平台 → octopus 通知（通用脚本，多平台共用）
#
# 用法: octopus-notify.sh AGENT [JSON]
#   AGENT  平台标识: zcode / cc / codex / opencode / kimi / mimo / minimax ...
#   JSON   可选。argv 风格平台（codex notify 把 payload 作为参数传入）经第 2 个参数传 JSON；
#          缺省从 stdin 读（Claude Code / zcode hook 风格）
#
# 已归一化的事件（推送给 octopus）:
#   task_complete       回合/任务结束（Stop / agent-turn-complete / session.idle）
#   permission_request  权限确认（PermissionRequest / permission.updated / 含 permission 的 Notification）
#   input_required      等待输入（含 waiting for your input 的 Notification）
#   notification        其他需要关注的通知
#
# 配置见 ~/.agents/hooks/octopus-notify.env。通知后台发送、任何失败都不影响调用方（始终 exit 0）。

ENV_FILE="${OCTOPUS_HOOK_ENV:-$HOME/.agents/hooks/octopus-notify.env}"
LOG_FILE="${OCTOPUS_HOOK_LOG:-$HOME/.agents/hooks/octopus-notify.log}"

[ -f "$ENV_FILE" ] && . "$ENV_FILE"
[ "${OCTOPUS_HOOK_ENABLED:-0}" = "1" ] || exit 0
[ -n "${OCTOPUS_HOOK_URL:-}" ] || exit 0

AGENT_NAME="${1:-unknown}"
shift 2>/dev/null

# ---------- 取 payload JSON：argv 优先，否则 stdin ----------
if [ -n "$1" ] && printf '%s' "$1" | jq -e . >/dev/null 2>&1; then
  input="$1"
else
  input=$(cat)
fi
[ -n "$input" ] || exit 0

jqr() { printf '%s' "$input" | jq -r "$1 // empty" 2>/dev/null; }

# ---------- 事件归一化（兼容各家事件名） ----------
raw_event=$(jqr '.hook_event_name // .type // .event')
raw_event_lower=$(printf '%s' "$raw_event" | tr '[:upper:]' '[:lower:]')
# cc 的 Notification 按 notification_type 精确分类（message 文案不可依赖）
notification_type=$(jqr '.notification_type // empty')

message=$(jqr '.message // .last_assistant_message // ."last-assistant-message" // empty')
tool_name=$(jqr '.tool_name // empty')

event=""
case "$raw_event_lower" in
  stop|agent-turn-complete|turn-ended|session.idle|session_idle)
    event="task_complete" ;;
  permissionrequest|permission.updated|permission_updated|permission.asked|permission_asked|permission_request)
    event="permission_request" ;;
  notification)
    case "$notification_type" in
      permission_prompt)  event="permission_request" ;;
      idle_prompt|agent_needs_input) event="input_required" ;;
      agent_completed)    event="task_complete" ;;
      *) event="notification" ;;
    esac
    if [ "$event" = "permission_request" ]; then
      [ -n "$message" ] || message="需要你确认权限后才会继续"
    fi ;;
  question.asked|question_asked) event="input_required" ;;
  stopfailure|session.error|session_error|error) event="error" ;;
  session.start|session_start) event="session_start" ;;
  session.end|session_end)     event="session_end" ;;
  *) exit 0 ;;  # 未识别的事件不推送，避免噪音
esac

case "$event" in
  permission_request)
    [ -n "$message" ] || message="工具 ${tool_name:-} 需要你确认权限后才会继续" ;;
  task_complete)
    # codex/cc 传回最后一条回复，截断为预览
    if [ ${#message} -gt 200 ]; then message="${message:0:200}…"; fi
    [ -n "$message" ] || message="任务执行完毕，等待你的下一步指示" ;;
esac

# ---------- 会话与项目信息 ----------
session_id=$(jqr '.session_id // ."turn-id" // .turn_id // .conversation_id // empty')
[ -n "$session_id" ] || session_id="${CLAUDE_SESSION_ID:-}"
cwd=$(jqr '.cwd // empty')
[ -n "$cwd" ] || cwd="${ZCODE_PROJECT_DIR:-${CLAUDE_PROJECT_DIR:-$PWD}}"
branch=$(git -C "$cwd" rev-parse --abbrev-ref HEAD 2>/dev/null)

# ---------- 可选节流（按 agent+会话） ----------
min_interval="${OCTOPUS_NOTIFY_MIN_INTERVAL:-0}"
if [ "$min_interval" -gt 0 ] 2>/dev/null && [ -n "$session_id" ]; then
  now=$(date +%s)
  marker="${TMPDIR:-/tmp}/octopus-hook-${AGENT_NAME}-$session_id"
  last=$(cat "$marker" 2>/dev/null || echo 0)
  if [ $((now - last)) -lt "$min_interval" ]; then
    exit 0
  fi
  echo "$now" > "$marker"
fi

payload=$(jq -n \
  --arg source "agent" \
  --arg agent "$AGENT_NAME" \
  --arg event "$event" \
  --arg session_id "$session_id" \
  --arg message "$message" \
  --arg project "$cwd" \
  --arg project_name "$(basename "$cwd")" \
  --arg branch "$branch" \
  '{source:$source, agent:$agent, event:$event, session_id:$session_id,
    message:$message, project:$project, project_name:$project_name, branch:$branch}')

(
  if curl -sS --max-time 8 -X POST -H 'Content-Type: application/json' \
      -d "$payload" "$OCTOPUS_HOOK_URL" >>"$LOG_FILE" 2>&1; then
    echo "[$(date '+%F %T')] ${AGENT_NAME}:${event} sent (session=$session_id)" >>"$LOG_FILE"
  else
    echo "[$(date '+%F %T')] ${AGENT_NAME}:${event} FAILED (session=$session_id)" >>"$LOG_FILE"
  fi
) >/dev/null 2>&1 &

# ---------- agent 侧回传（P2.4）：waiting 事件后台轮询确认结果 ----------
# 发出 permission_request/input_required 后轮询 octopus 的
# GET /api/v2/ext/agent/ack?session_id=...（X-API-Key 凭证）；
# ack != null 时把结果写日志 + 系统通知，让终端前的人即时知道 IM/网页侧已处理。
# 需要配置 OCTOPUS_EXT_API_KEY（/apikeys 页创建）；OCTOPUS_ACK_TIMEOUT=0 关闭轮询。
poll_ack() {
  [ -n "$session_id" ] || return 0
  [ -n "${OCTOPUS_EXT_API_KEY:-}" ] || return 0
  case "$event" in
    permission_request|input_required) ;;
    *) return 0 ;;
  esac
  local timeout="${OCTOPUS_ACK_TIMEOUT:-600}"
  [ "$timeout" -gt 0 ] 2>/dev/null || return 0
  local interval="${OCTOPUS_ACK_INTERVAL:-3}"
  local api_base="${OCTOPUS_API_BASE:-}"
  if [ -z "$api_base" ]; then
    # 从 hook URL 推导：scheme://host:port/api/v2
    api_base=$(printf '%s' "$OCTOPUS_HOOK_URL" | sed -E 's#^(https?://[^/]+)/api/v2/.*$#\1/api/v2#')
  fi

  local waited=0 body action by reason title
  while [ "$waited" -lt "$timeout" ]; do
    body=$(curl -sS --max-time 8 -H "X-API-Key: ${OCTOPUS_EXT_API_KEY}" \
      "${api_base}/ext/agent/ack?session_id=$(printf '%s' "$session_id" | jq -rRr @uri)" 2>/dev/null) || { sleep "$interval"; waited=$((waited + interval)); continue; }
    # ack 非 null：确认已发生
    if printf '%s' "$body" | jq -e '.data.ack != null' >/dev/null 2>&1; then
      action=$(printf '%s' "$body" | jq -r '.data.ack.action // empty')
      by=$(printf '%s' "$body" | jq -r '.data.ack.by // empty')
      reason=$(printf '%s' "$body" | jq -r '.data.ack.reason // empty')
      case "$action" in
        approve) title="${AGENT_NAME} 会话已被 ${by:-有人} 确认放行" ;;
        deny)    title="${AGENT_NAME} 会话已被 ${by:-有人} 拒绝${reason:+：$reason}" ;;
        done)    title="${AGENT_NAME} 会话已被 ${by:-有人} 结束" ;;
        *)       title="${AGENT_NAME} 会话确认结果: $action" ;;
      esac
      echo "[$(date '+%F %T')] ${AGENT_NAME}:${event} ACK action=$action by=$by reason=$reason (session=$session_id)" >>"$LOG_FILE"
      # 终端侧回写：macOS 通知 + 终端铃声（后台进程无 tty，系统通知最可靠）
      if command -v osascript >/dev/null 2>&1; then
        osascript -e "display notification \"${title//\"/}\" with title \"octopus\"" >/dev/null 2>&1 || true
      fi
      printf '\a' >/dev/tty 2>/dev/null || true
      return 0
    fi
    sleep "$interval"
    waited=$((waited + interval))
  done
  echo "[$(date '+%F %T')] ${AGENT_NAME}:${event} ACK timeout after ${timeout}s (session=$session_id)" >>"$LOG_FILE"
}
case "$event" in
  permission_request|input_required) poll_ack >/dev/null 2>&1 & ;;
esac

disown 2>/dev/null || true
exit 0
