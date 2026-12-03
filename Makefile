# issue2md 标准构建入口（specs/001-core-functionality/tasks.md T1.1）
# 默认目标：test —— 不带参数运行 make 等价于 make test
#
# CGO_ENABLED=1：Windows 上 go test -race 需要 cgo（本机需已安装 gcc）。
# 经 make export 注入子进程环境，不改动全局 go env 设置。

.PHONY: test build fmt vet web

export CGO_ENABLED = 1

test:
	go test ./... -race

build:
	go build ./cmd/issue2md

fmt:
	go fmt ./...

vet:
	go vet ./...

web:
	@echo web: placeholder - spec 4.1 US5 - not implemented yet
