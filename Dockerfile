# 构建阶段：仅在此阶段保留 Go 工具链和源代码。
FROM golang:1.27.4-alpine AS builder

WORKDIR /src

# 优先复制模块清单，让依赖下载层独立于源代码变化。
# go.sum* 兼容当前尚未生成 go.sum 的纯标准库项目。
COPY go.mod go.sum* ./
RUN go mod download

COPY . .

# 禁用 CGO 以生成静态二进制，并移除路径、符号和调试信息。
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/issue2md \
    ./cmd/issue2md

# 运行阶段：distroless 不含 shell 和包管理器，但包含访问 GitHub HTTPS API
# 所需的 CA 证书；nonroot 镜像默认使用 UID/GID 65532。
FROM gcr.io/distroless/static-debian12:nonroot AS final

COPY --from=builder /out/issue2md /usr/local/bin/issue2md

USER 65532:65532
ENTRYPOINT ["/usr/local/bin/issue2md"]
