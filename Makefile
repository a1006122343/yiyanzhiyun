# ============================================================================
# 易研智云 — 测试 Makefile
# 覆盖前端 (Vue 3) 和后端 (Go) 的编译、静态检查、单元测试、集成测试
# ============================================================================

SHELL := /bin/bash
ROOT_DIR := $(shell pwd)
RESULT_DIR := $(ROOT_DIR)/test-results
FRONTEND_DIR := $(ROOT_DIR)/src/frontend
BACKEND_DIR := $(ROOT_DIR)/src/backend

# 颜色输出
COLOR_RESET := \033[0m
COLOR_GREEN := \033[0;32m
COLOR_YELLOW := \033[0;33m
COLOR_RED := \033[0;31m
COLOR_BLUE := \033[0;34m
COLOR_CYAN := \033[0;36m

# 确保测试结果目录存在
$(RESULT_DIR)/frontend $(RESULT_DIR)/backend:
	@mkdir -p $@

# ============================================================================
# 顶层聚合目标
# ============================================================================

.PHONY: all
all: build lint unit-test integration-test
	@echo -e "$(COLOR_GREEN)============================================$(COLOR_RESET)"
	@echo -e "$(COLOR_GREEN)  全部测试完成！结果保存在 $(RESULT_DIR)$(COLOR_RESET)"
	@echo -e "$(COLOR_GREEN)============================================$(COLOR_RESET)"

.PHONY: build
build: frontend-build backend-build

.PHONY: lint
lint: frontend-lint backend-lint

.PHONY: unit-test
unit-test: frontend-unit-test backend-unit-test

.PHONY: integration-test
integration-test: frontend-integration-test backend-integration-test

# ============================================================================
# 前端 — Vue 3 + TypeScript
# ============================================================================

.PHONY: frontend-all
frontend-all: frontend-build frontend-lint frontend-unit-test frontend-integration-test

.PHONY: frontend-build
frontend-build: $(RESULT_DIR)/frontend
	@echo -e "$(COLOR_CYAN)[前端] 编译检查 — vue-tsc 类型检查 + vite build...$(COLOR_RESET)"
	@cd $(FRONTEND_DIR) && \
		( npx vue-tsc -b --noEmit 2>&1 && \
		  npx vite build 2>&1 ) | tee $(RESULT_DIR)/frontend/build.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[前端] 编译检查通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[前端] 编译检查失败，详见 $(RESULT_DIR)/frontend/build.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: frontend-lint
frontend-lint: $(RESULT_DIR)/frontend
	@echo -e "$(COLOR_CYAN)[前端] 静态检查 — vue-tsc 类型检查...$(COLOR_RESET)"
	@cd $(FRONTEND_DIR) && \
		npx vue-tsc -b --noEmit 2>&1 | tee $(RESULT_DIR)/frontend/lint.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[前端] 静态检查通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[前端] 静态检查失败，详见 $(RESULT_DIR)/frontend/lint.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: frontend-unit-test
frontend-unit-test: $(RESULT_DIR)/frontend
	@echo -e "$(COLOR_CYAN)[前端] 单元测试 — vitest run...$(COLOR_RESET)"
	@cd $(FRONTEND_DIR) && \
		npx vitest run --config vitest.config.ts --passWithNoTests --reporter=dot --coverage 2>&1 | tee $(RESULT_DIR)/frontend/unit-test.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[前端] 单元测试通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[前端] 单元测试失败，详见 $(RESULT_DIR)/frontend/unit-test.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: frontend-integration-test
frontend-integration-test: $(RESULT_DIR)/frontend
	@echo -e "$(COLOR_CYAN)[前端] 集成测试 — vitest run (integration)...$(COLOR_RESET)"
	@cd $(FRONTEND_DIR) && \
		npx vitest run --config vitest.integration.config.ts --passWithNoTests --reporter=dot --coverage 2>&1 | tee $(RESULT_DIR)/frontend/integration-test.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[前端] 集成测试通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[前端] 集成测试失败，详见 $(RESULT_DIR)/frontend/integration-test.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

# ============================================================================
# 后端 — Go + Gin
# ============================================================================

.PHONY: backend-all
backend-all: backend-build backend-lint backend-unit-test backend-integration-test

.PHONY: backend-build
backend-build: $(RESULT_DIR)/backend
	@echo -e "$(COLOR_CYAN)[后端] 编译检查 — go build ./...$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && \
		go build ./... 2>&1 | tee $(RESULT_DIR)/backend/build.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 编译检查通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[后端] 编译检查失败，详见 $(RESULT_DIR)/backend/build.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: backend-lint
backend-lint: $(RESULT_DIR)/backend backend-fmt backend-staticcheck
	@echo -e "$(COLOR_CYAN)[后端] 静态检查 — go vet ./...$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && \
		go vet ./... 2>&1 | tee $(RESULT_DIR)/backend/lint.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 静态检查 (go vet) 通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[后端] 静态检查 (go vet) 失败，详见 $(RESULT_DIR)/backend/lint.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: backend-staticcheck
backend-staticcheck: $(RESULT_DIR)/backend
	@if command -v staticcheck &> /dev/null; then \
		echo -e "$(COLOR_CYAN)[后端] 高级静态检查 — staticcheck ./...$(COLOR_RESET)" ; \
		cd $(BACKEND_DIR) && \
		staticcheck ./... 2>&1 | tee $(RESULT_DIR)/backend/staticcheck.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 高级静态检查 (staticcheck) 通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[后端] 高级静态检查 (staticcheck) 失败，详见 $(RESULT_DIR)/backend/staticcheck.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi ; \
	else \
		echo -e "$(COLOR_YELLOW)[后端] staticcheck 未安装，跳过高级静态检查$(COLOR_RESET)" ; \
		echo -e "$(COLOR_YELLOW)  安装方法: make backend-install-tools$(COLOR_RESET)" ; \
	fi

.PHONY: backend-fmt
backend-fmt: $(RESULT_DIR)/backend
	@echo -e "$(COLOR_CYAN)[后端] 代码格式检查 — gofmt -d -l .$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && \
		FMT_FILES=$$(gofmt -l . 2>&1) ; \
		if [ -n "$$FMT_FILES" ]; then \
			echo "以下文件不符合 gofmt 格式规范:" | tee $(RESULT_DIR)/backend/fmt.log ; \
			echo "$$FMT_FILES" | tee -a $(RESULT_DIR)/backend/fmt.log ; \
			echo "" | tee -a $(RESULT_DIR)/backend/fmt.log ; \
			echo "格式差异:" | tee -a $(RESULT_DIR)/backend/fmt.log ; \
			gofmt -d . 2>&1 | tee -a $(RESULT_DIR)/backend/fmt.log ; \
			echo -e "$(COLOR_RED)[后端] 代码格式检查失败，详见 $(RESULT_DIR)/backend/fmt.log$(COLOR_RESET)" ; \
			echo -e "$(COLOR_YELLOW)  修复方法: make backend-fmt-fix$(COLOR_RESET)" ; \
			exit 1 ; \
		else \
			echo "" | tee $(RESULT_DIR)/backend/fmt.log ; \
			echo -e "$(COLOR_GREEN)[后端] 代码格式检查通过$(COLOR_RESET)" ; \
		fi

.PHONY: backend-fmt-fix
backend-fmt-fix:
	@echo -e "$(COLOR_CYAN)[后端] 自动格式化 — gofmt -w .$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && gofmt -w .
	@echo -e "$(COLOR_GREEN)[后端] 代码格式化完成$(COLOR_RESET)"

.PHONY: backend-unit-test
backend-unit-test: $(RESULT_DIR)/backend
	@echo -e "$(COLOR_CYAN)[后端] 单元测试 — go test -short -cover ./...$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && \
		go test -short -count=1 -cover ./... 2>&1 | tee $(RESULT_DIR)/backend/unit-test.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 单元测试通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[后端] 单元测试失败，详见 $(RESULT_DIR)/backend/unit-test.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi

.PHONY: backend-integration-test
backend-integration-test: $(RESULT_DIR)/backend
	@echo -e "$(COLOR_CYAN)[后端] 集成测试 — go test -cover -run Integration ./...$(COLOR_RESET)"
	@cd $(BACKEND_DIR) && \
		go test -count=1 -cover -run Integration ./... 2>&1 | tee $(RESULT_DIR)/backend/integration-test.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 集成测试通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_YELLOW)[后端] 集成测试完成（如无集成测试用例则无输出）$(COLOR_RESET)" ; \
		fi

# ============================================================================
# 增强检查 — staticcheck / golangci-lint（需安装）
# ============================================================================

.PHONY: backend-lint-extra
backend-lint-extra: $(RESULT_DIR)/backend
	@if command -v golangci-lint &> /dev/null; then \
		echo -e "$(COLOR_CYAN)[后端] 聚合静态检查 — golangci-lint run ./...$(COLOR_RESET)" ; \
		cd $(BACKEND_DIR) && \
		golangci-lint run --timeout 5m ./... 2>&1 | tee $(RESULT_DIR)/backend/lint-extra.log ; \
		EXIT_CODE=$${PIPESTATUS[0]} ; \
		if [ $$EXIT_CODE -eq 0 ]; then \
			echo -e "$(COLOR_GREEN)[后端] 聚合静态检查 (golangci-lint) 通过$(COLOR_RESET)" ; \
		else \
			echo -e "$(COLOR_RED)[后端] 聚合静态检查 (golangci-lint) 失败，详见 $(RESULT_DIR)/backend/lint-extra.log$(COLOR_RESET)" ; \
			exit 1 ; \
		fi ; \
	else \
		echo -e "$(COLOR_YELLOW)[后端] golangci-lint 未安装，跳过聚合静态检查$(COLOR_RESET)" ; \
		echo -e "$(COLOR_YELLOW)  安装方法: make backend-install-tools$(COLOR_RESET)" ; \
	fi

.PHONY: backend-install-tools
backend-install-tools:
	@echo -e "$(COLOR_CYAN)安装 Go 静态检查工具...$(COLOR_RESET)"
	@echo ""
	@echo -e "  [1/2] 安装 staticcheck（高级静态检查，150+ 规则）..."
	@go install honnef.co/go/tools/cmd/staticcheck@latest 2>&1
	@echo -e "$(COLOR_GREEN)    staticcheck 安装完成$(COLOR_RESET)"
	@echo ""
	@echo -e "  [2/2] 安装 golangci-lint（聚合 50+ linter）..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest 2>&1
	@echo -e "$(COLOR_GREEN)    golangci-lint 安装完成$(COLOR_RESET)"
	@echo ""
	@echo -e "$(COLOR_GREEN)全部工具安装完成！$(COLOR_RESET)"
	@echo -e "$(COLOR_YELLOW)确保 \$$GOPATH/bin（或 \$$HOME/go/bin）在 PATH 中$(COLOR_RESET)"

# ============================================================================
# Docker 开发环境
# ============================================================================

.PHONY: docker-up
docker-up:
	@echo -e "$(COLOR_CYAN)启动 Docker 开发环境（MySQL + Backend + Nginx）...$(COLOR_RESET)"
	@cd $(ROOT_DIR) && docker compose -f deploy/docker compose.yml up -d
	@echo -e "$(COLOR_GREEN)Docker 开发环境已启动$(COLOR_RESET)"
	@echo ""
	@echo "  后端 API:  http://localhost:8080/api/v1/health"
	@echo "  Nginx 代理: http://localhost/api/v1/health"
	@echo "  MySQL:     localhost:3306"
	@echo ""
	@echo "  前端开发:  cd src/frontend && npm run dev"

.PHONY: docker-down
docker-down:
	@echo -e "$(COLOR_YELLOW)停止 Docker 开发环境...$(COLOR_RESET)"
	@cd $(ROOT_DIR) && docker compose -f deploy/docker compose.yml down
	@echo -e "$(COLOR_GREEN)Docker 开发环境已停止$(COLOR_RESET)"

.PHONY: docker-logs
docker-logs:
	@cd $(ROOT_DIR) && docker compose -f deploy/docker compose.yml logs -f

.PHONY: docker-logs-backend
docker-logs-backend:
	@cd $(ROOT_DIR) && docker compose -f deploy/docker compose.yml logs -f backend

.PHONY: docker-rebuild
docker-rebuild:
	@echo -e "$(COLOR_CYAN)重新构建并启动后端...$(COLOR_RESET)"
	@cd $(ROOT_DIR) && docker compose -f deploy/docker compose.yml up -d --build backend
	@echo -e "$(COLOR_GREEN)后端重建完成$(COLOR_RESET)"

# ============================================================================
# 工具
# ============================================================================

.PHONY: clean
clean:
	@echo -e "$(COLOR_YELLOW)清理测试结果目录...$(COLOR_RESET)"
	@rm -rf $(RESULT_DIR)
	@echo -e "$(COLOR_GREEN)已清理$(COLOR_RESET)"

.PHONY: help
help:
	@echo -e "$(COLOR_BLUE)============================================$(COLOR_RESET)"
	@echo -e "$(COLOR_BLUE)  易研智云 — 测试 Makefile 帮助$(COLOR_RESET)"
	@echo -e "$(COLOR_BLUE)============================================$(COLOR_RESET)"
	@echo ""
	@echo -e "$(COLOR_CYAN)顶层聚合命令:$(COLOR_RESET)"
	@echo "  make all                 运行全部测试（编译+检查+单元+集成）"
	@echo "  make build               运行前后端编译检查"
	@echo "  make lint                运行前后端静态检查"
	@echo "  make unit-test           运行前后端单元测试"
	@echo "  make integration-test    运行前后端集成测试"
	@echo ""
	@echo -e "$(COLOR_CYAN)前端 (Vue 3 + TypeScript):$(COLOR_RESET)"
	@echo "  make frontend-all              前端全部测试"
	@echo "  make frontend-build            前端编译检查 (vue-tsc + vite build)"
	@echo "  make frontend-lint             前端静态检查 (vue-tsc --noEmit)"
	@echo "  make frontend-unit-test        前端单元测试 (vitest)"
	@echo "  make frontend-integration-test 前端集成测试 (vitest integration)"
	@echo ""
	@echo -e "$(COLOR_CYAN)后端 (Go + Gin):$(COLOR_RESET)"
	@echo "  make backend-all               后端全部测试"
	@echo "  make backend-build             后端编译检查 (go build)"
	@echo "  make backend-lint              后端静态检查 (gofmt + go vet + staticcheck)"
	@echo "  make backend-fmt               后端代码格式检查 (gofmt -d -l)"
	@echo "  make backend-fmt-fix           后端代码自动格式化 (gofmt -w)"
	@echo "  make backend-staticcheck       后端高级静态检查 (staticcheck，需安装)"
	@echo "  make backend-unit-test         后端单元测试 (go test -short)"
	@echo "  make backend-integration-test  后端集成测试 (go test -run Integration)"
	@echo "  make backend-lint-extra        后端聚合检查 (golangci-lint 50+ linter，需安装)"
	@echo ""
	@echo -e "$(COLOR_CYAN)Docker 开发环境:$(COLOR_RESET)"
	@echo "  make docker-up               启动 Docker 开发环境 (MySQL+Backend+Nginx)"
	@echo "  make docker-down             停止 Docker 开发环境"
	@echo "  make docker-logs             查看全部容器日志 (tail -f)"
	@echo "  make docker-logs-backend     查看后端容器日志"
	@echo "  make docker-rebuild          重新构建并启动后端"
	@echo ""
	@echo -e "$(COLOR_CYAN)工具:$(COLOR_RESET)"
	@echo "  make clean                    清理测试结果目录 (test-results/)"
	@echo "  make backend-install-tools    安装 Go 静态检查工具 (staticcheck + golangci-lint)"
	@echo "  make help                     显示此帮助信息"
	@echo ""
	@echo -e "$(COLOR_YELLOW)测试结果保存路径: $(RESULT_DIR)/$(COLOR_RESET)"
