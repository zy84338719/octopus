#!/usr/bin/env bash
# 冒烟测试：构建二进制 → 临时端口启动（sqlite 临时库）→ /ping 探活 + 种子/迁移零报错 → 自动清理。
# 供 make smoke 与发布前自检使用。
set -euo pipefail
cd "$(dirname "$0")/.."

PORT=${SMOKE_PORT:-18899}
BIN=$(mktemp -u /tmp/octopus-smoke.XXXXXX)
CFG=etc/config-smoke.yaml
DB=data/octopus-smoke.db
LOG=/tmp/octopus-smoke.log

trap 'pkill -f "$BIN" 2>/dev/null || true; rm -f "$CFG" "$DB" "$DB-shm" "$DB-wal" "$BIN"' EXIT

echo "==> building"
go build -o "$BIN" .

echo "==> starting on :$PORT (sqlite $DB)"
sed -e "s/Port: 19015/Port: $PORT/" -e "s/port: 19016/port: $((PORT+1))/" -e "s|data/octopus.db|$DB|" etc/config-local.yaml > "$CFG"
OCTOPUS_ENCRYPTION_KEY=smoke-key "$BIN" -env smoke > "$LOG" 2>&1 &

for _ in $(seq 1 30); do
  sleep 1
  if curl -sf -m 2 "http://127.0.0.1:$PORT/ping" >/dev/null 2>&1; then
    if grep -qE 'Seed.*failed|AutoMigrate failed' "$LOG"; then
      echo "smoke FAIL: seed/migrate errors:"; grep -E 'Seed.*failed|AutoMigrate failed' "$LOG"; exit 1
    fi
    echo "smoke OK: /ping alive, seed/migrate clean"
    exit 0
  fi
done

echo "smoke FAIL: server not up in 30s, last log:"; tail -20 "$LOG"; exit 1
