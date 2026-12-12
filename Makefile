PROJECT   := gridsim
VERSION   := $(shell \
  if git describe --tags --exact-match >/dev/null 2>&1; then \
    git describe --tags | sed 's/^v//'; \
  else \
    TAG=$$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'); \
    COMMITS=$$(git rev-list --count $$(git describe --tags --abbrev=0 2>/dev/null)..HEAD 2>/dev/null); \
    HASH=$$(git rev-parse --short HEAD 2>/dev/null); \
    if [ -n "$$TAG" ]; then \
      echo "$${TAG}-dev+$${COMMITS}.$$HASH"; \
    else \
      echo "0.0.0-dev+$$HASH"; \
    fi; \
  fi)
DIST_VERSION := $(shell echo "$(VERSION)" | tr '+' '-')
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_BRANCH := $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
LDFLAGS   := -ldflags="-s -w -X main.version=$(VERSION) -X main.gitCommit=$(GIT_COMMIT) -X main.gitBranch=$(GIT_BRANCH)"
DIST_DIR  := dist
BIN_DIR   := bin

.PHONY: all build-linux-amd64 build-linux-arm64 build-windows build-all \
        deb-amd64 deb-arm64 deb compress clean smoke fmt vet \
        web-build dist

all: build-linux-amd64

# ── Linux amd64 ─────────────────────────────────────────
build-linux-amd64:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
		go build $(LDFLAGS) -o $(BIN_DIR)/$(PROJECT) ./cmd/gridsim/

# ── Linux arm64 (aarch64) ──────────────────────────────
build-linux-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
		go build $(LDFLAGS) -o $(BIN_DIR)/$(PROJECT)-arm64 ./cmd/gridsim/

# ── Windows amd64 (GUI subsystem: no console on double-click) ─────
build-windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
		go build -ldflags="-s -w -X main.version=$(VERSION) -X main.gitCommit=$(GIT_COMMIT) -X main.gitBranch=$(GIT_BRANCH) -H windowsgui" \
		-o $(BIN_DIR)/$(PROJECT).exe ./cmd/gridsim/

# ── MCP Server (stdio 协议, 供 AI Agent 调用) ───────────
build-mcp-linux-amd64:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
		go build $(LDFLAGS) -o $(BIN_DIR)/gridsim-mcp ./cmd/gridsim-mcp/

build-mcp-linux-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
		go build $(LDFLAGS) -o $(BIN_DIR)/gridsim-mcp-arm64 ./cmd/gridsim-mcp/

build-mcp-windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
		go build $(LDFLAGS) -o $(BIN_DIR)/gridsim-mcp.exe ./cmd/gridsim-mcp/

# ── 版本号文件 ──────────────────────────────────────────
version-file:
	@mkdir -p $(BIN_DIR)
	@echo "$(VERSION)" > $(BIN_DIR)/VERSION
	@echo "  ✔ VERSION = $(VERSION)"

# ── 全部二进制 ──────────────────────────────────────────
build-all: version-file build-linux-amd64 build-linux-arm64 build-windows build-mcp-linux-amd64 build-mcp-linux-arm64 build-mcp-windows
	@echo "  ✔ all binaries built"

# ── Web 前端构建 (需要 Node.js) ─────────────────────────
web-build:
	@if [ -d web ]; then \
		cd web && npm install --silent && npm run build; \
	else \
		echo "web/ directory not found, skipping frontend build"; \
	fi

# ── 完整构建 (含前端) ───────────────────────────────────
build-full: web-build build-linux-amd64

# ── 正式发行包 ──────────────────────────────────────────
# 唯一的发行链路：release.sh → build.sh → make-installer.sh
# 产物见 dist/，Linux 交付物是 gridsim-install-v*-linux-{amd64,arm64}.sh
dist:
	bash release.sh

# ── .deb 打包 ───────────────────────────────────────────
deb-amd64: build-linux-amd64
	@mkdir -p /tmp/deb-amd64/DEBIAN /tmp/deb-amd64/usr/local/bin
	cp $(BIN_DIR)/$(PROJECT) /tmp/deb-amd64/usr/local/bin/$(PROJECT)
	chmod 755 /tmp/deb-amd64/usr/local/bin/$(PROJECT)
	printf 'Package: %s\nVersion: %s\nSection: utils\nPriority: optional\nArchitecture: amd64\nMaintainer: GridSim <dev@example.com>\nDescription: IEC 60870-5-104 Simulator with Web Management\n Supports multi-instance IEC104 simulation with\n web-based configuration and monitoring.\nBuilt-Using: go1.22.5\n' $(PROJECT) $(DIST_VERSION) > /tmp/deb-amd64/DEBIAN/control
	cd /tmp/deb-amd64 && find . -type f ! -path './DEBIAN/*' -exec md5sum {} \; > DEBIAN/md5sums
	dpkg-deb --build /tmp/deb-amd64 $(BIN_DIR)/$(PROJECT)_$(DIST_VERSION)_amd64.deb
	@rm -rf /tmp/deb-amd64

deb-arm64: build-linux-arm64
	@mkdir -p /tmp/deb-arm64/DEBIAN /tmp/deb-arm64/usr/local/bin
	cp $(BIN_DIR)/$(PROJECT)-linux-arm64 /tmp/deb-arm64/usr/local/bin/$(PROJECT)
	chmod 755 /tmp/deb-arm64/usr/local/bin/$(PROJECT)
	printf 'Package: %s\nVersion: %s\nSection: utils\nPriority: optional\nArchitecture: arm64\nMaintainer: GridSim <dev@example.com>\nDescription: IEC 60870-5-104 Simulator with Web Management\n Supports multi-instance IEC104 simulation with\n web-based configuration and monitoring.\nBuilt-Using: go1.22.5\n' $(PROJECT) $(DIST_VERSION) > /tmp/deb-arm64/DEBIAN/control
	cd /tmp/deb-arm64 && find . -type f ! -path './DEBIAN/*' -exec md5sum {} \; > DEBIAN/md5sums
	dpkg-deb --build /tmp/deb-arm64 $(BIN_DIR)/$(PROJECT)_$(DIST_VERSION)_arm64.deb
	@rm -rf /tmp/deb-arm64

deb: deb-amd64 deb-arm64

# ── UPX 压缩 ────────────────────────────────────────────
compress: build-linux-amd64
	upx --best $(BIN_DIR)/$(PROJECT) \
		-o $(BIN_DIR)/$(PROJECT)-upx 2>/dev/null || true

# ── 冒烟测试 ────────────────────────────────────────────
smoke: build-linux-amd64
	@echo "=== 编译产物 ==="
	file $(BIN_DIR)/$(PROJECT)
	@echo ""
	@echo "=== 文件大小 ==="
	ls -lh $(BIN_DIR)/$(PROJECT)
	@echo ""
	@echo "=== 检查静态链接 ==="
	@ldd $(BIN_DIR)/$(PROJECT) 2>&1 | grep -q "statically linked" && \
		echo "✓ 静态链接" || echo "✓ 动态链接（需要运行时库）"
	@echo ""
	@echo "=== 版本信息 ==="
	@strings $(BIN_DIR)/$(PROJECT) | grep -E "^[0-9]+\.[0-9]+\.[0-9]+" || true
	@echo "OK"

# ── 测试 ─────────────────────────────────────────────────
test:
	go test ./pkg/...

test-verbose:
	go test -v ./pkg/...

# ── 清理 ─────────────────────────────────────────────────
clean:
	rm -rf $(BIN_DIR)/* $(DIST_DIR)/*

# ── 依赖管理 ─────────────────────────────────────────────
deps:
	go mod tidy
	go mod download

fmt:
	go fmt ./pkg/... ./cmd/...

vet:
	go vet ./pkg/... ./cmd/...
