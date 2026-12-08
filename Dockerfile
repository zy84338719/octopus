# ============================================================
# octopus (消息模板平台) Dockerfile
# ============================================================

ARG REGISTRY=docker.io
ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.21
FROM ${REGISTRY}/library/golang:${GO_VERSION}-alpine AS builder

# buildx 多架构构建时 TARGETARCH 自动注入；直接 docker build 时回退 amd64
ARG TARGETARCH
ARG ARCH

ENV GOPROXY=https://proxy.golang.org,direct

RUN apk add --no-cache tzdata git

WORKDIR /app

COPY go.mod go.sum ./
# 不使用 --mount=type=cache，保证 classic builder (DOCKER_BUILDKIT=0) 也能构建。
RUN go mod download

COPY . .

RUN chmod +x script/build.sh && \
    sh script/build.sh "${ARCH:-${TARGETARCH:-amd64}}" app

FROM ${REGISTRY}/library/alpine:${ALPINE_VERSION}
RUN apk add --no-cache ca-certificates tzdata && \
    ln -sf /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone && \
    addgroup -g 10001 octopus && \
    adduser -D -u 10001 -G octopus -h /app octopus
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder --chown=10001:10001 /app/app .
COPY --from=builder --chown=10001:10001 /app/etc ./etc
COPY --from=builder --chown=10001:10001 /app/script/bootstrap.sh .
RUN chmod +x bootstrap.sh && mkdir -p data logs && chown -R 10001:10001 /app
USER 10001:10001
EXPOSE 8080 9090
ENTRYPOINT ["./bootstrap.sh"]
CMD ["prod"]