.PHONY: all build install clean tidy format test vet lint run help version \
	cross-build termux install-termux check smoke release-dry-run

MAIN_PATH  := .
ALT_PATH   := ./cmd/huojianqiang
BUILD_PATH := build
APP_NAME   := huojianqiang

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/ctkqiang/huo_jian_qiang/internal/constants.BuildVersion=$(VERSION)

RUN := go run $(MAIN_PATH)

C_RESET := \033[0m
C_CYAN  := \033[36m
C_GREEN := \033[32m
C_GRAY  := \033[90m

all: build

# ---------------------------------------------------------------- 构建

build:
	@start=$$(date +%s); \
	mkdir -p $(BUILD_PATH); \
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_PATH)/$(APP_NAME) $(MAIN_PATH); \
	size=$$(wc -c < "$(BUILD_PATH)/$(APP_NAME)" | tr -d ' '); \
	elapsed=$$(( $$(date +%s) - start )); \
	printf "  $(C_GREEN)OK$(C_RESET) %s  $(C_GRAY)%s · %s bytes · %ds$(C_RESET)\n" "$(BUILD_PATH)/$(APP_NAME)" "$(VERSION)" "$$size" "$$elapsed"

install:
	go install -trimpath -ldflags "$(LDFLAGS)" $(MAIN_PATH)
	go install -trimpath -ldflags "$(LDFLAGS)" $(ALT_PATH)
	@printf "  $(C_GREEN)OK$(C_RESET) installed huo_jian_qiang + $(APP_NAME) ($(VERSION)) -> $$(go env GOPATH)/bin\n"

# Termux / Android：GOOS=android 是 Termux 下 go build 的目标三元组。
# 只产 arm64：32 位 android/arm 需要 cgo 外部链接，与「零依赖静态二进制」
# 的目标冲突；Termux 主流设备均为 aarch64。
termux:
	@mkdir -p $(BUILD_PATH)
	@CGO_ENABLED=0 GOOS=android GOARCH=arm64 \
		go build -trimpath -ldflags "$(LDFLAGS)" \
			-o "$(BUILD_PATH)/$(APP_NAME)-termux-arm64" $(MAIN_PATH)
	@printf "  $(C_CYAN)-->$(C_RESET) %s\n" "$(BUILD_PATH)/$(APP_NAME)-termux-arm64"
	@printf "  $(C_GREEN)OK$(C_RESET) termux 构建完成：拷到 \$$PREFIX/bin/$(APP_NAME)\n"

install-termux: termux
	@cp "$(BUILD_PATH)/$(APP_NAME)-termux-arm64" "$$PREFIX/bin/$(APP_NAME)"
	@chmod 755 "$$PREFIX/bin/$(APP_NAME)"
	@printf "  $(C_GREEN)OK$(C_RESET) 已安装到 \$$PREFIX/bin/$(APP_NAME)\n"

clean:
	@rm -rf $(BUILD_PATH)
	@printf "  $(C_GREEN)OK$(C_RESET) build/ cleaned\n"

# ---------------------------------------------------------------- 质量

tidy:
	go mod tidy
	@printf "  $(C_GREEN)OK$(C_RESET) go mod tidy\n"

format:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf "  $(C_GRAY)未格式化:$(C_RESET)\n%s\n" "$$unformatted"; \
		gofmt -w $$unformatted; \
	fi; \
	printf "  $(C_GREEN)OK$(C_RESET) gofmt\n"

test:
	go test -count=1 -timeout 300s ./...

test-race:
	CGO_ENABLED=1 go test -race -count=1 -timeout 300s ./...

cover:
	go test -count=1 -coverprofile=$(BUILD_PATH)/coverage.out ./...
	go tool cover -func=$(BUILD_PATH)/coverage.out | tail -1

vet:
	go vet ./...

# lint = 格式 + 静态检查 + 单测 + 交叉编译，发版前跑这一条就够。
lint: check test vet cross-build
	@printf "  $(C_GREEN)OK$(C_RESET) lint passed\n"

check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf "  未格式化文件:\n%s\n" "$$unformatted"; exit 1; \
	fi
	@printf "  $(C_GREEN)OK$(C_RESET) gofmt clean\n"

# 覆盖发布矩阵的全部目标（含 Termux 的 android/arm64），
# 任何平台编译失败都在提交阶段暴露，而不是等到发版。
cross-build:
	@mkdir -p $(BUILD_PATH)
	@start=$$(date +%s); count=0; \
	for target in \
		darwin/amd64 darwin/arm64 \
		linux/amd64 linux/arm64 linux/arm \
		windows/amd64 windows/arm64 \
		android/arm64 \
		freebsd/amd64; do \
		os=$${target%/*}; arch=$${target#*/}; \
		out="$(BUILD_PATH)/$(APP_NAME)-$$os-$$arch"; \
		[ "$$os" = "windows" ] && out="$$out.exe"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -trimpath -ldflags "$(LDFLAGS)" -o "$$out" $(MAIN_PATH) || exit 1; \
		count=$$((count + 1)); \
		printf "  $(C_CYAN)-->$(C_RESET) %s\n" "$$out"; \
	done; \
	elapsed=$$(( $$(date +%s) - start )); \
	printf "  $(C_GREEN)OK$(C_RESET) cross-build %d targets · %ds\n" "$$count" "$$elapsed"

# 两条 go install 路径都必须能编译，否则 README 里的安装命令是假的。
install-paths:
	@go build -o /dev/null $(MAIN_PATH)
	@go build -o /dev/null $(ALT_PATH)
	@printf "  $(C_GREEN)OK$(C_RESET) 两条安装路径均可编译\n"

smoke: build
	@./tests/cli_smoke.sh $(BUILD_PATH)/$(APP_NAME)

# ---------------------------------------------------------------- 运行

help:
	@$(RUN) help

version:
	@$(RUN) version

run:
	@$(RUN) $(ARGS)

release-dry-run: lint smoke install-paths
	@printf "  $(C_GREEN)OK$(C_RESET) 发布前检查通过 $(VERSION)\n"
