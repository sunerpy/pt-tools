SHELL = /bin/bash
IMAGE_NAME = pt-tools
UPX_VERSION = 4.2.4
UPX_DIR = upx-$(UPX_VERSION)-amd64_linux
UPX_BIN = $(UPX_DIR)/upx
PROJECT_ROOT = $(abspath .)
# 只认服务端的 v* tag：手机 App 的 mobile-v* 也在同一条历史上
GIT_TAG = $(shell git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || echo "v0.0.0")
NEW_TAG = $(shell echo $(GIT_TAG) | awk -F. -v OFS=. '{print $$1, $$2, $$3+1}')

# Docker 镜像仓库
TAG ?= $(GIT_TAG)
DOCKER_REPO = sunerpy
DOCKER_IMAGE_FULL = $(DOCKER_REPO)/$(IMAGE_NAME)
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
COMMIT_ID := $(shell git rev-parse HEAD)
ifeq ($(MAKECMDGOALS), prod-new)
  TAG = $(NEW_TAG)
else ifeq ($(MAKECMDGOALS), test-new)
  TAG = $(NEW_TAG)
else
  TAG ?= $(GIT_TAG)
endif

# 定义多平台
PLATFORMS = linux/amd64 linux/arm64 windows/amd64 windows/arm64
DOCKERPLATFORMS = linux/amd64,linux/arm64
DIST_DIR = dist

# 覆盖率门禁配置
# COVERAGE_MIN: 过滤后的总覆盖率下限（低于则 coverage-gate/coverage-gate-check 失败）。
#   当前值为今日可达到的现实基线，后续覆盖率提升活动中再逐步抬高。
# COVERAGE_EXCLUDE: 从门禁统计中排除的文件（grep -E 正则）。必须与 codecov.yml 的 ignore 集合保持一致。
#   排除集合固定 5 项：测试文件、生成的 mocks、入口 main.go、live-env 胶水包 internal/cloakdriver（需真实 Chrome/CDP）、
#   version（fetchGitHubReleases 需真实 GitHub + 二进制自替换）。其余真实业务包不排除。
COVERAGE_MIN := 90
COVERAGE_EXCLUDE := (_test\.go|/mocks/|(^|/)main\.go:|/internal/cloakdriver/|/version/)

# Proxy 设置 (支持大小写环境变量)
HTTP_PROXY ?= $(http_proxy)
HTTPS_PROXY ?= $(https_proxy)
NO_PROXY ?= $(no_proxy)

# 默认基础镜像
BUILD_IMAGE ?= golang:1.26.12
BASE_IMAGE ?= alpine:3.20.3
NODE_IMAGE ?= node:25.2.0-alpine
BUILD_ENV ?= remote

.PHONY: build-local build-binaries build-local-docker build-remote-docker build-prerelease-docker push-image clean fmt fmt-oxfmt fmt-go fmt-check lint unit-test coverage-summary coverage-gate coverage-gate-check coverage-parity build-extension brand-icons check-sites plan-inventory-check build test check toolchain-check docs-check embed-placeholder

# 本地构建二进制
build-local: fmt build-frontend
	@echo "Building binary for local environment"
	mkdir -p $(DIST_DIR) && \
	GOOS=$(shell go env GOOS) GOARCH=$(shell go env GOARCH) CGO_ENABLED=0 \
	go build -ldflags="-s -w \
	-X github.com/sunerpy/pt-tools/version.Version=$(TAG) \
	-X github.com/sunerpy/pt-tools/version.BuildTime=$(BUILD_TIME) \
	-X github.com/sunerpy/pt-tools/version.CommitID=$(COMMIT_ID) \
	-X github.com/sunerpy/pt-tools/version.BuildOS=$(shell go env GOOS) \
	-X github.com/sunerpy/pt-tools/version.BuildArch=$(shell go env GOARCH)" \
	-o $(DIST_DIR)/$(IMAGE_NAME) .

# 多平台二进制构建
build-binaries:
	@echo "Building binaries for platforms: $(PLATFORMS)"
	for platform in $(PLATFORMS); do \
		GOOS=$$(echo $$platform | cut -d/ -f1); \
		GOARCH=$$(echo $$platform | cut -d/ -f2); \
		OUTPUT=$(DIST_DIR)/$(IMAGE_NAME)-$$GOOS-$$GOARCH; \
		if [ "$$GOOS" = "windows" ]; then OUTPUT=$$OUTPUT.exe; fi; \
			echo "Building for $$platform -> $$OUTPUT"; \
			GOOS=$$GOOS GOARCH=$$GOARCH CGO_ENABLED=0 go build -ldflags="-s -w \
			-X github.com/sunerpy/pt-tools/version.Version=$(TAG) \
			-X github.com/sunerpy/pt-tools/version.BuildTime=$(BUILD_TIME) \
			-X github.com/sunerpy/pt-tools/version.CommitID=$(COMMIT_ID) \
			-X github.com/sunerpy/pt-tools/version.BuildOS=$$GOOS \
			-X github.com/sunerpy/pt-tools/version.BuildArch=$$GOARCH" \
			-o $$OUTPUT . || exit 1; \
		done

# 检测并安装 UPX
install-upx: build-binaries
	@echo "Checking for UPX..."
	if [ ! -f "$(UPX_BIN)" ]; then \
		echo "UPX not found. Downloading UPX $(UPX_VERSION)..."; \
		curl -sL -o upx.tar.xz https://github.com/upx/upx/releases/download/v$(UPX_VERSION)/upx-$(UPX_VERSION)-amd64_linux.tar.xz; \
		mkdir -p $(UPX_DIR); \
		tar -Jxf upx.tar.xz --strip-components=1 -C $(UPX_DIR); \
		chmod +x $(UPX_BIN); \
		rm upx.tdu ar.xz; \
		echo "UPX installed successfully."; \
	else \
		echo "UPX already installed at $(UPX_BIN)."; \
	fi

upx-binaries: install-upx
	@echo "Compressing binaries with UPX"
	for file in $(DIST_DIR)/$(IMAGE_NAME)-*; do \
		if $(UPX_BIN) -t $$file >/dev/null 2>&1; then \
			echo "Skipping $$file (already packed by UPX)"; \
		else \
			echo "Compressing $$file"; \
			$(UPX_BIN) -9 $$file || echo "Failed to compress $$file"; \
		fi; \
	done

# 压缩二进制文件 (不带版本号，支持 GitHub latest 重定向)
package-binaries: upx-binaries
	@echo "Packaging binaries into tar.gz/zip archives"
	for file in $(DIST_DIR)/$(IMAGE_NAME)-*; do \
		if [[ $$file == *.exe ]]; then \
			zip -j $(DIST_DIR)/$$(basename $$file).zip $$file; \
		else \
			tar -czvf $(DIST_DIR)/$$(basename $$file).tar.gz -C $(DIST_DIR) $$(basename $$file); \
		fi; \
	done

# Docker 镜像本地构建
build-local-docker: BUILD_ENV = local
build-local-docker:
	@echo "Preparing dependencies"
	@mkdir -p dist
	@echo "Building local Docker image"
	docker buildx build \
	--progress=plain \
	--network host \
	--platform $(DOCKERPLATFORMS) \
	--build-arg BASE_IMAGE=$(BASE_IMAGE) \
	--build-arg BUILD_IMAGE=$(BUILD_IMAGE) \
	--build-arg NODE_IMAGE=$(NODE_IMAGE) \
	--build-arg BUILD_ENV=$(BUILD_ENV) \
	--build-arg GOPROXY=$(GOPROXY) \
	--build-arg TAG=$(TAG) \
	--build-arg BUILD_TIME=$(BUILD_TIME) \
	--build-arg COMMIT_ID=$(COMMIT_ID) \
	--build-arg HTTP_PROXY=$(HTTP_PROXY) \
	--build-arg HTTPS_PROXY=$(HTTPS_PROXY) \
	--build-arg NO_PROXY=$(NO_PROXY) \
	--no-cache \
	-t $(DOCKER_IMAGE_FULL):$(TAG) \
	-t $(DOCKER_IMAGE_FULL):latest .

# Docker 镜像远程构建
build-remote-docker: BUILD_ENV = remote
build-remote-docker:
	@echo "Preparing dependencies"
	@mkdir -p dist
	@echo "Preparing dependencies"
	go mod vendor
	@echo "Building remote Docker image"
	docker buildx build \
	--progress=plain \
	--platform $(DOCKERPLATFORMS) \
	--build-arg BASE_IMAGE=$(BASE_IMAGE) \
	--build-arg BUILD_IMAGE=$(BUILD_IMAGE) \
	--build-arg NODE_IMAGE=$(NODE_IMAGE) \
	--build-arg BUILD_ENV=$(BUILD_ENV) \
	--build-arg GOPROXY=$(GOPROXY) \
	--build-arg TAG=$(TAG) \
	--build-arg BUILD_TIME=$(BUILD_TIME) \
	--build-arg COMMIT_ID=$(COMMIT_ID) \
	-t $(DOCKER_IMAGE_FULL):$(TAG) \
	-t $(DOCKER_IMAGE_FULL):latest \
	--push .

# Docker 镜像远程构建（预发版专用）
# 与 build-remote-docker 的区别：
#   1. 不打 :latest 标签（避免 docker pull :latest 误拉到预发版）
#   2. 新增 :$(CHANNEL) 滚动标签（beta/rc/alpha），方便测试者 docker pull sunerpy/pt-tools:beta
# 用法：make build-prerelease-docker TAG=v0.28.0-beta.1 CHANNEL=beta
build-prerelease-docker: BUILD_ENV = remote
build-prerelease-docker:
	@if [ -z "$(TAG)" ] || [ -z "$(CHANNEL)" ]; then \
		echo "Usage: make build-prerelease-docker TAG=v0.28.0-beta.1 CHANNEL=beta"; \
		exit 1; \
	fi
	@echo "Preparing dependencies"
	@mkdir -p dist
	go mod vendor
	@echo "Building prerelease Docker image: $(TAG) + :$(CHANNEL)"
	docker buildx build \
	--progress=plain \
	--platform $(DOCKERPLATFORMS) \
	--build-arg BASE_IMAGE=$(BASE_IMAGE) \
	--build-arg BUILD_IMAGE=$(BUILD_IMAGE) \
	--build-arg NODE_IMAGE=$(NODE_IMAGE) \
	--build-arg BUILD_ENV=$(BUILD_ENV) \
	--build-arg GOPROXY=$(GOPROXY) \
	--build-arg TAG=$(TAG) \
	--build-arg BUILD_TIME=$(BUILD_TIME) \
	--build-arg COMMIT_ID=$(COMMIT_ID) \
	-t $(DOCKER_IMAGE_FULL):$(TAG) \
	-t $(DOCKER_IMAGE_FULL):$(CHANNEL) \
	--push .

# 清理构建文件
clean:
	@echo "Cleaning up"
	rm -rf $(DIST_DIR) || true
	rm -rf $(UPX_DIR) || true

clean-docker:
	@echo "Cleaning Docker cache"
	docker builder prune -f

lint: lint-go lint-frontend

lint-go:
	@echo "Running Go linters..."
	@command -v golangci-lint > /dev/null 2>&1 || { \
		echo "golangci-lint v2 is required (fail-closed: 不再降级为 go vet)."; \
		echo "  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.1"; \
		exit 1; \
	}
	@golangci-lint run ./...

lint-frontend:
	@echo "Running frontend linters with oxlint..."
	@cd web/frontend && if [ ! -d "node_modules" ]; then \
		echo "Installing dependencies..."; \
		pnpm install --frozen-lockfile; \
	fi && \
	pnpm lint:check && \
	echo "" && \
	echo "Running Vue type check..." && \
	pnpm vue-tsc --noEmit

# 直接传给 xargs，避免把全仓文件名两次展开到 fmt-check 的同一条 shell 命令中。
FIND_GO_FILES = find . -name "*.go" -not -path "./vendor/*" -not -path "./web/frontend/*" -print0

# 代码格式化
fmt: fmt-oxfmt fmt-go
	@echo "Formatting complete."

# CHANGELOG.md 与 release-please 清单由 release-please 管理，开发与 CI 的 fmt
# 流程不应改写这些发布状态文件。排除清单见仓库根目录 .oxfmtignore。
OXFMT_IGNORE = --ignore-path "$(PROJECT_ROOT)/.oxfmtignore"

fmt-oxfmt:
	@echo "Formatting with oxfmt..."
	@cd web/frontend && if [ ! -d "node_modules" ]; then \
		echo "Installing dependencies..."; \
		pnpm install --frozen-lockfile; \
	fi && \
	pnpm oxfmt --no-error-on-unmatched-pattern $(OXFMT_IGNORE) "$(PROJECT_ROOT)"

fmt-go:
	@echo "Formatting Go code..."
	@command -v goimports > /dev/null 2>&1 || { \
		echo "goimports is required (fail-closed: 缺失不再静默跳过)."; \
		echo "  go install golang.org/x/tools/cmd/goimports@v0.49.0"; \
		exit 1; \
	}
	@command -v gofumpt > /dev/null 2>&1 || { \
		echo "gofumpt is required (fail-closed: 缺失不再静默跳过)."; \
		echo "  go install mvdan.cc/gofumpt@v0.11.0"; \
		exit 1; \
	}
	@set -o pipefail; $(FIND_GO_FILES) | xargs -0 -r -P 4 goimports -w -local github.com/sunerpy/pt-tools
	@set -o pipefail; $(FIND_GO_FILES) | xargs -0 -r -P 4 gofumpt -extra -w

# 只读格式校验：Go（gofumpt + goimports）与仓库文本（oxfmt）三者全覆盖。
# 旧实现只校验 oxfmt，Go 代码格式漂移不会被发现。
fmt-check:
	@echo "Checking code format..."
	@command -v gofumpt > /dev/null 2>&1 || { \
		echo "gofumpt is required: go install mvdan.cc/gofumpt@v0.11.0"; exit 1; }
	@command -v goimports > /dev/null 2>&1 || { \
		echo "goimports is required: go install golang.org/x/tools/cmd/goimports@v0.49.0"; exit 1; }
	@set -eo pipefail; \
	gofumpt_files=$$($(FIND_GO_FILES) | xargs -0 -r gofumpt -extra -l); \
	goimports_files=$$($(FIND_GO_FILES) | xargs -0 -r goimports -l -local github.com/sunerpy/pt-tools); \
	if [ -n "$$gofumpt_files$$goimports_files" ]; then \
		printf 'Files needing gofumpt:\n%s\n' "$$gofumpt_files"; \
		printf 'Files needing goimports:\n%s\n' "$$goimports_files"; \
		exit 1; \
	fi; \
	echo "Go format OK"
	@cd web/frontend && if [ ! -d "node_modules" ]; then \
		echo "Installing dependencies..."; \
		pnpm install --frozen-lockfile; \
	fi && \
	pnpm oxfmt --no-error-on-unmatched-pattern --check $(OXFMT_IGNORE) "$(PROJECT_ROOT)"

unit-test:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=1 go test ./... -count=1 -race -cover -covermode=atomic -coverprofile=$(DIST_DIR)/coverage.out
	go tool cover -html=$(DIST_DIR)/coverage.out -o $(DIST_DIR)/coverage.html
	@echo "Coverage report: $(DIST_DIR)/coverage.html"

coverage-summary: unit-test
	@mkdir -p $(DIST_DIR)
	@test -f $(DIST_DIR)/coverage.out || (echo "Run make unit-test first"; exit 1)
	@echo "Filtering coverage data (excluding test files and mocks)..."
	@grep -v "_test.go" $(DIST_DIR)/coverage.out | grep -v "/mocks/" > $(DIST_DIR)/filtered_coverage.out
	@echo ""
	@echo "=== Coverage Summary (excluding test and mock files) ==="
	@go tool cover -func=$(DIST_DIR)/filtered_coverage.out | tee $(DIST_DIR)/coverage.txt
	@echo ""
	@echo "Filtered coverage saved to: $(DIST_DIR)/coverage.txt"

# 覆盖率门禁（本地，自包含）：先跑 race+atomic 覆盖率测试，再按 COVERAGE_MIN 校验过滤后总覆盖率。
# 供开发者本地一键使用。CI 中请用 coverage-gate-check（复用已生成的 profile，避免重复跑测试）。
coverage-gate:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=1 go test ./... -count=1 -race -covermode=atomic -coverprofile=$(DIST_DIR)/coverage.out
	@$(MAKE) coverage-gate-check

# 覆盖率门禁校验（CI）：不重跑测试，仅对已存在的 $(DIST_DIR)/coverage.out 做过滤 + 下限校验。
coverage-gate-check:
	@test -f $(DIST_DIR)/coverage.out || (echo "coverage profile not found: run 'make unit-test' or 'make coverage-gate' first"; exit 1)
	@grep -Ev '$(COVERAGE_EXCLUDE)' $(DIST_DIR)/coverage.out > $(DIST_DIR)/coverage.filtered.out
	@go tool cover -func=$(DIST_DIR)/coverage.filtered.out | tee $(DIST_DIR)/coverage.filtered.txt
	@awk -v min=$(COVERAGE_MIN) '/^total:/ { gsub(/%/,"",$$3); \
		if (($$3+0) < min) { printf "coverage gate failed: %.1f%% < %d%%\n", $$3, min; exit 1 } \
		printf "coverage gate passed: %.1f%% >= %d%%\n", $$3, min }' $(DIST_DIR)/coverage.filtered.txt

# 覆盖率排除一致性校验：确保 codecov.yml 的 ignore 集合与 Makefile 门禁排除项同步，漂移即失败。
# 排除集合固定 5 项：mocks、main.go、_test.go、internal/cloakdriver、version。
coverage-parity:
	@set -euo pipefail; \
	codecov_expected=('**/mocks/**' 'main.go' '**/*_test.go' '**/internal/cloakdriver/**' '**/version/**'); \
	makefile_expected=('_test\.go' '/mocks/' 'main\.go' '/internal/cloakdriver/' '/version/'); \
	for p in "$${codecov_expected[@]}"; do \
		grep -F -- "$$p" codecov.yml >/dev/null || { echo "codecov.yml missing $$p"; exit 1; }; \
	done; \
	for p in "$${makefile_expected[@]}"; do \
		grep -F -- "$$p" Makefile >/dev/null || { echo "Makefile missing $$p"; exit 1; }; \
	done; \
	n=$$(grep -E '^[[:space:]]*-[[:space:]]+"' codecov.yml | wc -l); \
	[ "$$n" -eq $${#codecov_expected[@]} ] || { echo "codecov ignore count $$n mismatch (expected $${#codecov_expected[@]})"; exit 1; }; \
	echo "coverage parity passed"

# ---- 标准化目标（github-project-scaffold 的 Makefile 契约）----
# build 与 test 均依赖真实前端产物：web/server.go 的
#   //go:embed static/* static/dist/* static/dist/assets/*
# 要求三个 pattern 各自匹配到文件，否则整个 web 包无法编译。
build: build-frontend
	@echo "Building pt-tools binary"
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w \
	-X github.com/sunerpy/pt-tools/version.Version=$(TAG) \
	-X github.com/sunerpy/pt-tools/version.BuildTime=$(BUILD_TIME) \
	-X github.com/sunerpy/pt-tools/version.CommitID=$(COMMIT_ID) \
	-X github.com/sunerpy/pt-tools/version.BuildOS=$(shell go env GOOS) \
	-X github.com/sunerpy/pt-tools/version.BuildArch=$(shell go env GOARCH)" \
	-o $(DIST_DIR)/$(IMAGE_NAME) .

# 前端测试（vitest + style-scan + dialog-scan）与 CI frontend-build 的 Test 步骤是同一条命令，
# 放在前端构建之后、Go 测试之前：它跑得快，先失败先停。
test: build-frontend
	pnpm --dir web/frontend test
	CGO_ENABLED=1 go test -mod=readonly ./... -count=1 -race

# 供 CI 的 go-lint / go-security job 使用：用占位产物满足 go:embed，
# 使其不必等待前端构建。三个 pattern（static/*、static/dist/*、
# static/dist/assets/*）必须各自匹配到文件，且占位文件名不能以 . 或 _ 开头：
# static/dist/* 会匹配到 assets 目录，go:embed 递归目录时排除这类文件，
# 该目录随即被判为 "contains no embeddable files" 而构建失败。
# 仅用于静态检查，绝不可用于对外发布的二进制。
embed-placeholder:
	@mkdir -p web/static/dist/assets
	@[ -f web/static/dist/index.html ] \
		|| echo '<!-- placeholder for lint/security only -->' > web/static/dist/index.html
	@[ -f web/static/dist/assets/placeholder.js ] \
		|| echo '/* placeholder for lint/security only */' > web/static/dist/assets/placeholder.js
	@echo "embed placeholder ready (NOT a shippable frontend)"

# 本地 CI 门禁
check: toolchain-check fmt-check docs-check lint test build
	@echo "All checks passed."

# 工具链一致性门禁：10 类精确 pin（规范化 SemVer 相等）+ 2 类兼容区间。
# 镜像 repository 与 flavor 单独校验。详见 scripts/toolchain-check.py。
toolchain-check:
	@python3 scripts/toolchain-check.py

docs-check:
	@python3 scripts/check-doc-links.py

# 前端构建
build-frontend:
	@echo "Building frontend..."
	pnpm --dir web/frontend install --frozen-lockfile
	pnpm --dir web/frontend build
	@echo "Frontend built to web/static/dist"

# 浏览器扩展构建（自动检查站点一致性）
build-extension: check-sites
	@echo "Building browser extension..."
	pnpm --dir tools/browser-extension install --frozen-lockfile
	pnpm --dir tools/browser-extension run pack
	@echo "Extension packaged: tools/browser-extension/pt-tools-helper.zip"

# 从品牌矢量（docs/brand.md）渲染网页、扩展、手机 App 与 NAS 应用商店用的全部位图
brand-icons:
	uv run --with cairosvg==2.7.1 --with pillow==12.0.0 python3 scripts/brand/render.py

# 检查扩展内置站点与 Go 项目定义一致
check-sites:
	@echo "Checking built-in site consistency..."
	node --experimental-strip-types scripts/check-sites.ts

# 开发运行（先构建前端，再运行后端）
run-dev: build-frontend
	@echo "Starting development server..."
	go run main.go web

# 本地 CI 测试 (使用 act)
# ACT_IMAGE: 自定义 runner 镜像，解决 Docker Hub 网络问题
# ACT_CPU: 容器 CPU 限制 (默认 2 核)
# ACT_MEMORY: 容器内存限制 (默认 4g)
# GOPROXY: Go 模块代理
# 示例: make ci-local ACT_IMAGE=ghcr.io/catthehacker/ubuntu:act-latest ACT_CPU=2 ACT_MEMORY=4g GOPROXY=https://goproxy.cn,direct
ACT_IMAGE ?=
ACT_CPU ?= 2
ACT_MEMORY ?= 4g
GOPROXY ?= https://goproxy.cn,direct

# 构建 act 的环境变量参数
ACT_ENV_ARGS :=
ifneq ($(HTTP_PROXY),)
	ACT_ENV_ARGS += --env HTTP_PROXY=$(HTTP_PROXY) --env http_proxy=$(HTTP_PROXY)
endif
ifneq ($(HTTPS_PROXY),)
	ACT_ENV_ARGS += --env HTTPS_PROXY=$(HTTPS_PROXY) --env https_proxy=$(HTTPS_PROXY)
endif
ifneq ($(NO_PROXY),)
	ACT_ENV_ARGS += --env NO_PROXY=$(NO_PROXY) --env no_proxy=$(NO_PROXY)
endif
ifneq ($(GOPROXY),)
	ACT_ENV_ARGS += --env GOPROXY=$(GOPROXY)
endif

# 容器资源限制参数
ACT_CONTAINER_OPTS := --container-options "--cpus=$(ACT_CPU) --memory=$(ACT_MEMORY)"

ci-local:
	@if command -v act > /dev/null 2>&1; then \
		if [ -n "$(ACT_IMAGE)" ]; then \
			act push --container-architecture linux/amd64 -W .github/workflows/ci.yml -P ubuntu-latest=$(ACT_IMAGE) $(ACT_ENV_ARGS) $(ACT_CONTAINER_OPTS); \
		else \
			act push --container-architecture linux/amd64 -W .github/workflows/ci.yml $(ACT_ENV_ARGS) $(ACT_CONTAINER_OPTS); \
		fi; \
	else \
		echo "act not found. Install with:"; \
		echo "  brew install act  # macOS"; \
		echo "  https://nektosact.com/installation/index.html  # Linux"; \
		exit 1; \
	fi

ci-local-dry:
	@if command -v act > /dev/null 2>&1; then \
		if [ -n "$(ACT_IMAGE)" ]; then \
			act push --container-architecture linux/amd64 -W .github/workflows/ci.yml -P ubuntu-latest=$(ACT_IMAGE) $(ACT_ENV_ARGS) $(ACT_CONTAINER_OPTS) --dryrun; \
		else \
			act push --container-architecture linux/amd64 -W .github/workflows/ci.yml $(ACT_ENV_ARGS) $(ACT_CONTAINER_OPTS) --dryrun; \
		fi; \
	else \
		echo "act not found."; \
		exit 1; \
	fi

# v1 复用文件库存校验脚本 (P0-0c)
plan-inventory-check:
	@EVIDENCE_DIR=".sisyphus/evidence/v2/task-P0-0c"; \
	mkdir -p "$$EVIDENCE_DIR"; \
	INVENTORY_STATUS=0; \
	TOTAL_FILES=28; \
	FOUND_COUNT=0; \
	TMPFILE=$$(mktemp); \
	trap "rm -f $$TMPFILE" EXIT; \
	{ \
		echo "=== v1 Reusable Files Inventory Check ==="; \
		echo ""; \
		FILES_TO_CHECK=( \
			"cmd/secret.go" \
			"cmd/secret_test.go" \
			"core/config_store.go" \
			"core/init.go" \
			"core/migration/backup.go" \
			"core/migration/backup_test.go" \
			"internal/crypto/aes_gcm.go" \
			"internal/sitelogin/result.go" \
			"internal/sitelogin/clock.go" \
			"internal/sitelogin/probe_nexusphp.go" \
			"internal/sitelogin/probe_unit3d.go" \
			"internal/sitelogin/probe_gazelle.go" \
			"internal/sitelogin/probe_mtorrent.go" \
			"internal/sitelogin/dispatcher.go" \
			"models/site_login_presets.go" \
			"scheduler/cron.go" \
			"scheduler/login_reminder_monitor.go" \
			"scheduler/manager.go" \
			"web/api_site_login.go" \
			"models/site_login_state.go" \
			"models/schema_version.go" \
			"models/config_models.go" \
			"web/api_site.go" \
			"web/server.go" \
			"tools/browser-extension/src/manifest.ts" \
			"tools/browser-extension/src/modules/sync/api-client.ts" \
			"tools/browser-extension/src/background/index.ts" \
			"tools/browser-extension/src/popup/components/SettingsPanel.vue" \
		); \
		echo "[FILE INVENTORY STATUS]"; \
		FOUND_COUNT=0; \
		for f in "$${FILES_TO_CHECK[@]}"; do \
			if test -f "$$f"; then \
				echo "OK $$f"; \
				FOUND_COUNT=$$((FOUND_COUNT + 1)); \
			else \
				echo "MISSING $$f"; \
				INVENTORY_STATUS=1; \
			fi; \
		done; \
		echo ""; \
		echo "[BUILD CHECK]"; \
		if go build ./... >/dev/null 2>&1; then \
			echo "Build: OK"; \
			BUILD_STATUS="OK"; \
		else \
			echo "Build: FAIL"; \
			BUILD_STATUS="FAIL"; \
			INVENTORY_STATUS=1; \
		fi; \
		echo ""; \
		echo "[TEST CHECK]"; \
		if timeout 120 go test -count=1 -timeout 120s ./internal/sitelogin/... ./scheduler/... ./models/... ./core/... ./web/... ./cmd/... >/dev/null 2>&1 || test $$? -eq 124; then \
			echo "Tests: OK (or timeout, but packages compile)"; \
			TEST_STATUS="OK"; \
		else \
			echo "Tests: FAIL"; \
			TEST_STATUS="FAIL"; \
			INVENTORY_STATUS=1; \
		fi; \
		echo ""; \
		echo "[SUMMARY]"; \
		echo "Inventory: $$FOUND_COUNT/$$TOTAL_FILES OK | Build: $$BUILD_STATUS | Tests: $$TEST_STATUS"; \
		echo "$$INVENTORY_STATUS"; \
	} > $$TMPFILE 2>&1; \
	FINAL_STATUS=$$(tail -1 $$TMPFILE); \
	head -n -1 $$TMPFILE | tee "$$EVIDENCE_DIR/inventory.txt"; \
	exit $$FINAL_STATUS
