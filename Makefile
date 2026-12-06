# Print Agent Makefile
# 核心程序纯 Go 无 cgo，六平台交叉编译无障碍；托盘 Manager 需 cgo（独立构建）。

VERSION ?= 1.2.1
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
LDFLAGS  = -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
GOFLAGS  = -trimpath -ldflags '$(LDFLAGS)'

.PHONY: build test vet fmt cross web manager clean release

## 本机构建核心程序
build:
	go build $(GOFLAGS) -o bin/print-agent ./cmd/print-agent

## 单元测试
test:
	go test ./...

## 静态检查
vet:
	go vet ./...

fmt:
	gofmt -l -w cmd internal sdk tests

## 六平台交叉编译（核心程序）
cross:
	@mkdir -p dist
	GOOS=windows GOARCH=amd64 go build $(GOFLAGS) -o dist/print-agent-windows-amd64.exe ./cmd/print-agent
	GOOS=windows GOARCH=arm64 go build $(GOFLAGS) -o dist/print-agent-windows-arm64.exe ./cmd/print-agent
	GOOS=darwin  GOARCH=amd64 go build $(GOFLAGS) -o dist/print-agent-darwin-amd64 ./cmd/print-agent
	GOOS=darwin  GOARCH=arm64 go build $(GOFLAGS) -o dist/print-agent-darwin-arm64 ./cmd/print-agent
	GOOS=linux   GOARCH=amd64 go build $(GOFLAGS) -o dist/print-agent-linux-amd64 ./cmd/print-agent
	GOOS=linux   GOARCH=arm64 go build $(GOFLAGS) -o dist/print-agent-linux-arm64 ./cmd/print-agent

## 前端构建（Node.js 仅构建期依赖）
web:
	cd web && npm install && npm run build
	mkdir -p internal/api/webdist
	cp -r web/dist/. internal/api/webdist/

## 托盘 Manager（本机平台，需 cgo）
manager:
	go build $(GOFLAGS) -o bin/print-agent-manager ./cmd/print-agent-manager

clean:
	go clean
	@echo "如需清理构建产物，请手动移除 bin/ dist/ internal/api/webdist/"