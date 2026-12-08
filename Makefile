.PHONY: run build build-go build-frontend test test-race vet lint fmt swagger smoke smoke-gw secret-scan clean

run: ## 本地启动（sqlite，HTTP :19015 / RPC :19016；本地默认加密密钥仅开发用）
	OCTOPUS_ENCRYPTION_KEY=$${OCTOPUS_ENCRYPTION_KEY:-dev-local-key} go run main.go -env local

test: ## 单元测试 + 鉴权链集成测试
	go test ./...

test-race: ## 带竞态检测的全量测试（发布前建议）
	go test -race ./...

vet: ## 静态检查（含测试文件）
	go vet ./...

lint: ## gofmt 门禁 + staticcheck（配置见 staticcheck.conf）+ 依赖漏洞扫描
	@out=$$(gofmt -l internal pkg main.go spa.go router.go router_test.go); \
	if [ -n "$$out" ]; then echo "gofmt 未格式化:"; echo "$$out"; exit 1; fi
	staticcheck ./...
	govulncheck ./...

fmt: ## gofmt 全仓手写层（生成代码 biz/model 除外）
	gofmt -w internal pkg main.go spa.go router.go router_test.go

build: build-frontend ## 全量构建（前端 → public/ 内嵌 + 后端二进制）
	CGO_ENABLED=0 go build -o octopus .

build-go: ## 仅编译后端（不重建前端）
	CGO_ENABLED=0 go build -o octopus .

build-frontend: ## 构建前端（输出到 public/，需随仓库提交；锁文件 pnpm-lock.yaml）
	cd frontend && pnpm install --frozen-lockfile && pnpm run build

swagger: ## IDL 变更后刷新 swagger/openapi.yaml（thrift2openapi + 后处理）
	bash script/gen_swagger.sh

smoke: ## 冒烟：临时端口起进程，/ping 探活 + 种子零报错检查，自动清理
	bash script/smoke.sh

smoke-gw: ## 立证冒烟：gateway_trust 三态（未呈现放行/伪造 401/合法签名通过+过期窗）
	bash script/gwtrust_smoke.sh

secret-scan: ## 全历史密钥扫描（需安装 gitleaks）
	gitleaks detect --source . --log-opts=--all --redact

clean: ## 清理构建产物
	rm -f octopus
