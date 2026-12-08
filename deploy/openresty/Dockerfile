# octopus web 入口镜像：OpenResty 托管前端静态资源 + 反向代理后端/登录链路
#
# 构建（仓库根目录执行，前端构建在镜像内完成）：
#   docker build -f deploy/openresty/Dockerfile \
#     -t ghcr.io/zy84338719/octopus-web:main-$(git rev-parse --short HEAD) .
#
# 运行时环境变量：
#   OCTOPUS_UPSTREAM   octopus 后端地址（k8s 内默认 http://octopus:8080）
#   PASSPORT_UPSTREAM  登录服务地址（可选；不接入外部登录服务时指向同一后端）

# ── 前端构建 ──
FROM node:22-alpine AS web
WORKDIR /src/frontend
ARG NPM_REGISTRY=https://registry.npmjs.org
ARG PNPM_VERSION=11.25.0
RUN npm config set registry ${NPM_REGISTRY} && npm install -g pnpm@${PNPM_VERSION}
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
# 直接调 vite build（pnpm run build 会额外生成 Go embed 存根 public.go 并跑 vue-tsc，镜像内不需要）
# 产物输出到独立目录 /out（--emptyOutDir 清空重建）
RUN pnpm exec vite build --outDir /out --emptyOutDir \
    && rm -f /out/public.go

# ── OpenResty 运行时 ──
FROM openresty/openresty:1.27.1.2-alpine
COPY --from=web /out /usr/share/nginx/html
COPY deploy/openresty/nginx.conf.template /etc/octopus/nginx.conf.template
COPY deploy/openresty/entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh \
    && mkdir -p /tmp/client_body /tmp/proxy
ENV OCTOPUS_UPSTREAM=http://octopus:8080 \
    PASSPORT_UPSTREAM=http://passport:8080
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]