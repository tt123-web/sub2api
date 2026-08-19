# Repository Guidelines

## 项目结构
`backend/` 是 Go 后端，包含接口、迁移、测试和嵌入资源。`frontend/` 是 Vue 3 + Vite 前端，单测通常放在 `src/**/__tests__/`。`deploy/` 存放 Docker Compose、安装脚本和服务器模板。`docs/` 放功能文档和运维说明，`assets/` 放共享静态资源。

## 构建、测试与开发
- `make build`：同时构建后端和前端。
- `make test`：运行后端测试、前端 lint、类型检查和关键 Vitest 用例。
- `make -C backend test`：只跑 Go 测试。
- `pnpm --dir frontend run build`：构建前端。
- `pnpm --dir frontend run lint:check` / `pnpm --dir frontend run typecheck`：检查前端代码质量。

发布镜像请在本地构建，例如 `deploy/build_image.sh` 或 `docker build -f Dockerfile .`。生产服务器只做镜像加载和容器替换，不在服务器上编译。

## 代码风格与命名
Go 代码使用 `gofmt`，包名保持短小、全小写。前端沿用 TypeScript、Vue SFC 和现有 ESLint 规则。文件名尽量表达职责，例如 `*_service.go`、`*_test.go`、`*.spec.ts`。

## 测试规范
Go 测试和被测代码放在一起，函数名使用 `TestXxx`。前端测试放在 `frontend/src/**/__tests__/`，命名用 `*.spec.ts`。涉及高风险改动时，至少跑根目录 `Makefile` 里的关键前端测试，再补相关后端包测试。

## 提交与 PR

提交信息通常是简短祈使句，常见前缀有 `fix:`、`feat:`、`chore:`，也会保留上游 merge commit。PR 需要说明改动范围、配置或迁移影响，前端或接口变化时附截图或示例。

## 安全与部署
不要提交密钥、`.env`、数据库凭据或 SSH key。`deploy/.env`、`backend/config.yaml` 和生产数据目录都应视为本地/服务器私有配置。

## 部署记录
当前生产部署信息如下：服务器 `root@154.36.184.1`，主机名 `RainYun-UUCrik4A`，工作站 SSH key 路径 `C:\Users\windows11\.ssh\sub2api_deploy`，当前镜像 tag `sub2api:blackjack-client-type-20260722-embed`，最近同步的上游提交 `0e82efe48951cb7da1f8554639afdeab05bf16b8`。
