# issue2md 标准构建入口。
# 默认目标：test —— 不带参数运行 make 等价于 make test。
#
# Windows 上 go test -race 需要 CGO 和 gcc；仅通过 make 注入子进程环境，
# 不修改全局 go env 设置。

.DEFAULT_GOAL := test

.PHONY: build cli web test lint docker-build clean fmt vet

export CGO_ENABLED = 1

GO ?= go
GOLANGCI_LINT ?= golangci-lint
DOCKER ?= docker
BIN_DIR ?= bin
CLI_BINARY ?= $(BIN_DIR)/issue2md-cli
WEB_BINARY ?= $(BIN_DIR)/issue2md-web
DOCKER_IMAGE ?= issue2md:latest

build: cli web

cli:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(CLI_BINARY) ./cmd/issue2md

web:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(WEB_BINARY) ./cmd/issue2mdweb

test:
	$(GO) test -race ./...

lint:
	$(GOLANGCI_LINT) run ./...

docker-build:
	$(DOCKER) build -t $(DOCKER_IMAGE) .

clean:
	rm -rf $(BIN_DIR) issue2md issue2md.exe

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...
