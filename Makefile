# SAR Report Makefile
# 项目名称
APP_NAME := sar_report
VERSION := 1.0.0
BUILD_TIME := $(shell date +%Y-%m-%d_%H:%M:%S)
GO_VERSION := $(shell go version | awk '{print $$3}')

# 编译参数
LDFLAGS := -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME)"

# 默认目标
.PHONY: all
all: build

# 构建
.PHONY: build
build:
	@echo "构建 $(APP_NAME)..."
	@go build $(LDFLAGS) -o bin/$(APP_NAME) .
	@echo "构建完成: bin/$(APP_NAME)"

# 运行
.PHONY: run
run:
	@go run main.go stats

# 运行指定目录
.PHONY: run-dir
run-dir:
	@if [ -z "$(DIR)" ]; then \
		echo "请指定目录: make run-dir DIR=/path/to/sar"; \
		exit 1; \
	fi
	@go run main.go stats --dir $(DIR)

# 只显示内存统计
.PHONY: memory
memory:
	@go run main.go stats -m

# 只显示磁盘统计
.PHONY: disk
disk:
	@go run main.go stats -d

# 只显示网络统计
.PHONY: network
network:
	@go run main.go stats -n

# 安装到系统
.PHONY: install
install: build
	@echo "安装 $(APP_NAME) 到 /usr/local/bin..."
	@sudo cp bin/$(APP_NAME) /usr/local/bin/
	@echo "安装完成"

# 卸载
.PHONY: uninstall
uninstall:
	@echo "卸载 $(APP_NAME)..."
	@sudo rm -f /usr/local/bin/$(APP_NAME)
	@echo "卸载完成"

# 清理
.PHONY: clean
clean:
	@echo "清理构建产物..."
	@rm -rf bin/
	@go clean
	@echo "清理完成"

# 测试
.PHONY: test
test:
	@go test -v ./...

# 代码检查
.PHONY: lint
lint:
	@which golangci-lint > /dev/null || go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@golangci-lint run ./...

# 格式化代码
.PHONY: fmt
fmt:
	@go fmt ./...
	@echo "代码格式化完成"

# 更新依赖
.PHONY: deps
deps:
	@go mod tidy
	@go mod download
	@echo "依赖更新完成"

# 跨平台编译
.PHONY: build-all
build-all:
	@echo "跨平台编译..."
	@mkdir -p bin
	@GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o bin/$(APP_NAME)-linux-amd64 .
	#@GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o bin/$(APP_NAME)-linux-arm64 .
	#@GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o bin/$(APP_NAME)-darwin-amd64 .
	#@GOOS=darwin GOARCH=arm64 go build $(LDFLAGS) -o bin/$(APP_NAME)-darwin-arm64 .
	#@GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o bin/$(APP_NAME)-windows-amd64.exe .
	@echo "跨平台编译完成"

# 显示帮助
.PHONY: help
help:
	@echo "SAR Report - SAR 数据统计工具"
	@echo ""
	@echo "使用方法:"
	@echo "  make build        构建程序"
	@echo "  make run          运行程序（默认目录）"
	@echo "  make run-dir DIR= 指定目录运行"
	@echo "  make memory       只显示内存统计"
	@echo "  make disk         只显示磁盘统计"
	@echo "  make network      只显示网络统计"
	@echo "  make install      安装到系统"
	@echo "  make uninstall    从系统卸载"
	@echo "  make clean        清理构建产物"
	@echo "  make test         运行测试"
	@echo "  make lint         代码检查"
	@echo "  make fmt          格式化代码"
	@echo "  make deps         更新依赖"
	@echo "  make build-all    跨平台编译"
	@echo "  make help         显示帮助"
	@echo ""
	@echo "版本: $(VERSION)"
	@echo "Go版本: $(GO_VERSION)"

# 显示版本
.PHONY: version
version:
	@echo "$(APP_NAME) v$(VERSION)"
