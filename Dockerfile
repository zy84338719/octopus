# ============================================================
# octopus (消息模板平台) Dockerfile
# ============================================================

ARG REGISTRY=docker.io
ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.21
FROM ${REGISTRY}/library/golang:${GO_VERSION}-alpine AS builder

ARG ARCH=amd64

ENV GOPROXY=https://proxy.golang.org,direct

RUN apk add --no-cache tzdata git

WORKDIR /app

COPY go.mod go.sum ./
# 不使用 --mount=type=cache，保证 classic builder (DOCKER_BUILDKIT=0) 也能构建。
RUN go mod download

COPY . .

RUN chmod +x script/build.sh && \
    sh script/build.sh ${ARCH} app

FROM ${REGISTRY}/library/alpine:${ALPINE_VERSION}
RUN apk add --no-cache ca-certificates tzdata && \
    ln -sf /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /app/app .
COPY --from=builder /app/etc ./etc
COPY --from=builder /app/script/bootstrap.sh .
RUN chmod +x bootstrap.sh
EXPOSE 8080 9090
ENTRYPOINT ["./bootstrap.sh"]
CMD ["prod"]