# ===== LifeMall 后端生产镜像（多阶段构建） =====
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Go 模块代理（国内构建加速），可按需替换
ENV GOPROXY=https://goproxy.cn,direct \
    CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=amd64

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -trimpath -ldflags="-s -w" -o /app/bin/server ./cmd/server

# ===== 运行阶段 =====
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && ln -sf /usr/share/zoneinfo/Asia/Shanghai /etc/localtime \
    && echo "Asia/Shanghai" > /etc/timezone

ENV TZ=Asia/Shanghai \
    APP_CONF=/app/config/prod.yml

COPY --from=builder /app/bin/server /app/server
COPY config/prod.yml /app/config/prod.yml
RUN mkdir -p /app/storage/logs /app/storage/imgs

EXPOSE 8081

ENTRYPOINT ["/app/server", "-conf", "/app/config/prod.yml"]
