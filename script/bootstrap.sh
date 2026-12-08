#!/bin/sh
# 容器启动脚本
ENV=${1:-dev}
exec ./app -env ${ENV}
