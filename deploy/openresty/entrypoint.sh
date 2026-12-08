#!/bin/sh
# octopus web 入口启动脚本：渲染 nginx 配置（环境变量 → 模板占位符）后前台启动 OpenResty。
set -e

: "${OCTOPUS_UPSTREAM:=http://octopus:8080}"
: "${PASSPORT_UPSTREAM:=http://passport:8080}"

sed -e "s|\${OCTOPUS_UPSTREAM}|$OCTOPUS_UPSTREAM|g" \
    -e "s|\${PASSPORT_UPSTREAM}|$PASSPORT_UPSTREAM|g" \
    /etc/octopus/nginx.conf.template > /tmp/nginx.conf

exec /usr/local/openresty/bin/openresty -c /tmp/nginx.conf -g "daemon off;"
