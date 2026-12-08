#!/bin/sh
# 编译脚本 - 统一产物名为 app
# 用法: ./script/build.sh [arch] [output]
# 示例: ./script/build.sh arm64 output/bin/app
set -e

# 支持 linux/arm64 或 arm64 两种格式
INPUT_ARCH=${1:-$(go env GOARCH)}
ARCH=$(echo "${INPUT_ARCH}" | sed 's|linux/||')
OUTPUT=${2:-output/bin/app}

mkdir -p $(dirname ${OUTPUT})

GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
BUILD_TIME=$(date -u '+%Y-%m-%dT%H:%M:%SZ')

MOD="github.com/oekit/core"
LDFLAGS="-s -w -X '${MOD}/version.BuildCommit=${GIT_COMMIT}' -X '${MOD}/version.BuildBranch=${GIT_BRANCH}' -X '${MOD}/version.BuildTime=${BUILD_TIME}'"

echo "Building for linux/${ARCH} -> ${OUTPUT}"
# -mod=mod 强制 go mod 模式：依赖按 go.mod 从 proxy/模块缓存解析，
# 即使本机残留 vendor/ 目录也不会自动切 vendor 构建（stale vendor 会带进旧依赖）
CGO_ENABLED=0 GOOS=linux GOARCH=${ARCH} GOFLAGS=-mod=mod go build -ldflags "${LDFLAGS}" -o ${OUTPUT}

echo "Build success: ${OUTPUT} ($(file ${OUTPUT} | cut -d: -f2))"
