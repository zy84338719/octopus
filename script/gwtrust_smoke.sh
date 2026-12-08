#!/usr/bin/env bash
# gateway_trust 立证冒烟：临时端口起进程（开启 zeus.gateway_trust，回环豁免关闭
# + 来源网段不含本机 = 签名是唯一立证，生产推荐形态）→ 三态验证 → 自动清理。
#
#   A. 未呈现（无身份头）→ 放行，/api/v2/user/info 回显 anonymous（免认证路径零回归）
#   B. 呈现未立证（伪造 X-Auth-* 无签名 / 时间戳过期）→ 401
#   C. 合法 HMAC-SHA256 签名（openssl 独立实现，非复用库代码）→ 放行且身份回显正确
#
# 与 script/smoke.sh 同款基建（临时 config + sqlite 临时库 + trap 清理）。
# 签名规范串与网关 init.lua / mw.GatewayCanonical 三方同源：
#   method "\n" uri "\n" uid "\n" username "\n" roleIDs "\n" authorized "\n" mcp "\n" ts
set -euo pipefail
cd "$(dirname "$0")/.."

PORT=${GW_SMOKE_PORT:-18898}
SECRET=${ZEUS_GATEWAY_HMAC_SECRET:-gw-smoke-secret}
BIN=$(mktemp -u /tmp/octopus-gwsmoke.XXXXXX)
CFG=etc/config-gwsmoke.yaml
DB=data/octopus-gwsmoke.db
LOG=/tmp/octopus-gwsmoke.log

trap 'pkill -f "$BIN" 2>/dev/null || true; rm -f "$CFG" "$DB" "$DB-shm" "$DB-wal" "$BIN"' EXIT

echo "==> building"
go build -o "$BIN" .

echo "==> generating config (gateway_trust enabled, loopback trust off)"
sed -e "s/Port: 19015/Port: $PORT/" \
    -e "s/port: 19016/port: $((PORT+1))/" \
    -e "s|data/octopus.db|$DB|" \
    -e 's|^  # gateway_trust:|  gateway_trust:|' \
    -e 's|^  #   enabled: true|    enabled: true|' \
    -e 's|^  #   secret: |    secret: |' \
    -e 's|^  #   trusted_sources: |    trusted_sources: |' \
    -e 's|^  #   trust_loopback: false|    trust_loopback: false|' \
    etc/config-local.yaml > "$CFG"
if ! grep -q '^    enabled: true' "$CFG"; then
  echo "gwtrust smoke FAIL: gateway_trust block not generated (config-local.yaml drifted?)"; exit 1
fi

echo "==> starting on :$PORT (sqlite $DB)"
ZEUS_GATEWAY_HMAC_SECRET=$SECRET OCTOPUS_ENCRYPTION_KEY=smoke-key \
  "$BIN" -env gwsmoke > "$LOG" 2>&1 &

UP=0
for _ in $(seq 1 30); do
  sleep 1
  if curl -sf -m 2 "http://127.0.0.1:$PORT/ping" >/dev/null 2>&1; then UP=1; break; fi
done
if [ "$UP" != 1 ]; then
  echo "gwtrust smoke FAIL: server not up in 30s, last log:"; tail -20 "$LOG"; exit 1
fi
if ! grep -q 'trust verification enabled' "$LOG"; then
  echo "gwtrust smoke FAIL: gateway trust wrapper not registered:"; grep -E 'gateway' "$LOG" || true; exit 1
fi

BASE="http://127.0.0.1:$PORT/api/v2/user/info"
fail=0

# A. 未呈现：无身份头 → 200 + anonymous
code=$(curl -s -o /tmp/gwsmoke-a.json -w '%{http_code}' "$BASE")
if [ "$code" = 200 ] && grep -q '"userId":"anonymous"' /tmp/gwsmoke-a.json; then
  echo "  A not-presented → 200 anonymous  OK"
else
  echo "  A not-presented: want 200+anonymous, got $code $(cat /tmp/gwsmoke-a.json)"; fail=1
fi

# B1. 伪造：仅身份头无签名 → 401（回环豁免已关）
code=$(curl -s -o /dev/null -w '%{http_code}' \
  -H 'X-Auth-User-ID: evil' -H 'X-Auth-Username: attacker' -H 'X-Auth-Role-IDs: 1' "$BASE")
if [ "$code" = 401 ]; then
  echo "  B1 forged unsigned → 401  OK"
else
  echo "  B1 forged unsigned: want 401, got $code"; fail=1
fi

# B2. 伪造：签名但时间戳过期（>90s 窗）→ 401
TS_OLD=$(( $(date +%s) - 300 ))
CANON_OLD=$(printf 'GET\n/api/v2/user/info\nu-smoke\nsmoke-user\n2,3\n\nfalse\n%s' "$TS_OLD")
SIG_OLD=$(printf '%s' "$CANON_OLD" | openssl dgst -sha256 -hmac "$SECRET" -binary | base64)
code=$(curl -s -o /dev/null -w '%{http_code}' \
  -H 'X-Auth-User-ID: u-smoke' -H 'X-Auth-Username: smoke-user' -H 'X-Auth-Role-IDs: 2,3' \
  -H 'X-Auth-MCP: false' -H "X-Auth-Timestamp: $TS_OLD" -H "X-Auth-Signature: $SIG_OLD" "$BASE")
if [ "$code" = 401 ]; then
  echo "  B2 stale timestamp → 401  OK"
else
  echo "  B2 stale timestamp: want 401, got $code"; fail=1
fi

# C. 合法签名（openssl 独立算 HMAC，钉跨实现一致性）→ 200 + 身份回显
TS=$(date +%s)
CANON=$(printf 'GET\n/api/v2/user/info\nu-smoke\nsmoke-user\n2,3\n\nfalse\n%s' "$TS")
SIG=$(printf '%s' "$CANON" | openssl dgst -sha256 -hmac "$SECRET" -binary | base64)
code=$(curl -s -o /tmp/gwsmoke-c.json -w '%{http_code}' \
  -H 'X-Auth-User-ID: u-smoke' -H 'X-Auth-Username: smoke-user' -H 'X-Auth-Role-IDs: 2,3' \
  -H 'X-Auth-MCP: false' -H "X-Auth-Timestamp: $TS" -H "X-Auth-Signature: $SIG" "$BASE")
if [ "$code" = 200 ] && grep -q '"userId":"u-smoke"' /tmp/gwsmoke-c.json && grep -q '"role":"user"' /tmp/gwsmoke-c.json; then
  echo "  C valid signature → 200 identity  OK"
else
  echo "  C valid signature: want 200+u-smoke+user, got $code $(cat /tmp/gwsmoke-c.json)"; fail=1
fi

# C2. admin 角色口径：签名 roleIDs 含超管 "1" → role=admin（身份链 IsAdmin 端到端）
CANON2=$(printf 'GET\n/api/v2/user/info\nu-admin\nadmin-user\n1,9\n\nfalse\n%s' "$TS")
SIG2=$(printf '%s' "$CANON2" | openssl dgst -sha256 -hmac "$SECRET" -binary | base64)
code=$(curl -s -o /tmp/gwsmoke-c2.json -w '%{http_code}' \
  -H 'X-Auth-User-ID: u-admin' -H 'X-Auth-Username: admin-user' -H 'X-Auth-Role-IDs: 1,9' \
  -H 'X-Auth-MCP: false' -H "X-Auth-Timestamp: $TS" -H "X-Auth-Signature: $SIG2" "$BASE")
if [ "$code" = 200 ] && grep -q '"role":"admin"' /tmp/gwsmoke-c2.json; then
  echo "  C2 signed admin role → admin  OK"
else
  echo "  C2 signed admin role: want 200+admin, got $code $(cat /tmp/gwsmoke-c2.json)"; fail=1
fi

if [ "$fail" = 0 ]; then
  echo "gwtrust smoke OK: 5/5"
else
  echo "gwtrust smoke FAIL, server log tail:"; tail -30 "$LOG"; exit 1
fi
