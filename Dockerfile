# 阶段 1: 编译环境
# 关键修改：将 1.21 改为 1.24
FROM golang:1.24-alpine AS builder

# 1. 换源加速安装编译工具
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories && \
    apk add --no-cache gcc musl-dev

WORKDIR /app

# 2. 设置 Go 代理加速依赖下载（必须在 go mod download 之前）
ENV GOPROXY=https://goproxy.cn,direct

# 拷贝依赖文件
COPY go.mod go.sum ./
RUN go mod download

# 3. 拷贝源代码并编译
COPY . .
RUN go build -o chainscan-api ./cmd/main.go

# 阶段 2: 运行环境
FROM alpine:latest
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/chainscan-api .

EXPOSE 8080

CMD ["./chainscan-api"]