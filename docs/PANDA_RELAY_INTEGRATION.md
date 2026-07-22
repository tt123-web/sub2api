# Panda Relay 集成说明

> 最后核对：2026-07-17 13:32，Asia/Shanghai。主运维交接位于 Panda Relay 仓库 `OPERATIONS_HANDOFF.md`，当前工作站路径为 `E:\git\panda-relay`。本文不得记录任何真实服务 Token、完整设备密钥或设备/账号标识。

## 当前基线

- 源码目录：`H:\sub2api-main\sub2api`
- 分支：`feat/account-custom-headers`
- Panda 集成代码基线：`cc3a3ea7`
- 线上镜像：`sub2api:panda-logs-3d-20260717`
- 镜像代码对应 `cc3a3ea7`；二进制版本元数据为 `cc3a3ea7-3dlogs`。
- 最后核对时应用容器为 `healthy`、重启次数 0，Panda 内部接口返回 200，PostgreSQL 与 Redis 未重启。
- `deploy/docker-stage/` 是已有未跟踪目录，不属于 Panda 集成提交。

## 架构与职责

Sub2API 为 Panda Relay 提供设备密钥、服务端试用计量、单设备绑定、管理审计和运行日志存储。Panda Relay 通过受保护的内部接口调用；管理员通过 Sub2API 后台操作。

```text
Panda Relay -> X-Panda-Service-Token -> /api/v1/internal/panda-licenses/*
                                              |
                                              v
                 panda_licenses / panda_license_audits / panda_relay_logs
                                              ^
                                              |
                         Admin UI -> /api/v1/admin/panda-licenses/*
```

服务端只保存设备密钥 SHA-256 摘要。密钥明文仅在签发响应中返回一次，并由 Panda Relay 客户端使用 Windows DPAPI 保存。

## 代码位置

| 领域 | 文件 |
| --- | --- |
| 配置 | `backend/internal/config/config.go` |
| 授权业务 | `backend/internal/service/panda_license.go` |
| 日志业务 | `backend/internal/service/panda_relay_log.go` |
| PostgreSQL | `backend/internal/repository/panda_license_repo.go`、`panda_relay_log_repo.go` |
| 内部处理器 | `backend/internal/handler/panda_license_handler.go`、`panda_relay_log_handler.go` |
| 管理处理器 | `backend/internal/handler/admin/panda_license_handler.go`、`panda_relay_log_handler.go` |
| 路由 | `backend/internal/server/routes/panda_license.go`、`admin.go` |
| 前端 | `frontend/src/views/admin/PandaLicensesView.vue`、`frontend/src/api/admin/pandaLicenses.ts` |
| 菜单与中文 | `frontend/src/components/layout/AppSidebar.vue`、`frontend/src/i18n/locales/zh/admin/pandaLicenses.ts` |
| 迁移 | `173_panda_licenses.sql`、`174_panda_relay_logs.sql`、`175_panda_license_notes.sql` |

## 内部接口

所有内部接口位于 `/api/v1/internal/panda-licenses`，由 `X-Panda-Service-Token` 鉴权：

- `POST /apply`：首次申请或持当前密钥自助重新申请。
- `POST /activate`：校验密钥哈希和设备绑定。
- `POST /status`：刷新在线状态、认证状态和剩余试用时间。
- `POST /consume`：按服务器时间累计未认证设备用量，并校验 `key_version`。
- `GET /list`、`POST /import`：中继启动时同步和幂等迁移旧授权数据。
- `POST /logs`：批量接收已脱敏运行日志，单批最多 100 条。

服务 Token 由 `PANDA_LICENSE_SERVICE_TOKEN` 提供。相关非敏感默认值：

- `PANDA_LICENSE_TRIAL_SECONDS_PER_DAY=300`
- `PANDA_LICENSE_TRIAL_DELAY_SECONDS=60`
- `PANDA_LICENSE_ONLINE_TTL_SECONDS=15`

## 管理后台

路由为 `/admin/panda-licenses`，左侧菜单中文为“设备密钥”。页面包含“设备密钥”和“运行日志”页签，支持搜索、筛选、备注、认证/取消认证、停用/启用、重置用量、重新签发和审计记录。

管理 API 位于 `/api/v1/admin/panda-licenses`，包含列表、日志、审计和各状态变更接口。状态变更必须写入 `panda_license_audits`，重新签发必须增加 `key_version` 并使旧会话失效。

## 数据与保留策略

- `panda_licenses`：密钥编号、哈希、版本、设备绑定、租户、认证/停用状态、每日用量、在线时间和备注。
- `panda_license_audits`：认证、停用、用量重置、重新签发、自助重新申请和备注变更审计。
- `panda_relay_logs`：结构化运行日志。事件 ID 唯一，支持时间、级别、租户和事件筛选。
- 运行日志保留 3 天。清理不是 Cron；每次 `IngestLogs` 成功入库时，同一事务删除 `received_at` 早于 3 天的数据。
- 上报端与入库端都必须遮蔽 Token、Authorization、Cookie、密码、设备标识、完整密钥、JWT 和长账号号段。
- 后台日志表启用固定列布局和 1280px 最小宽度，避免 10 秒静默刷新时表头跳动。

## 授权行为

- 密钥绑定单个设备；密钥摘要匹配但设备不一致时拒绝激活。
- 同一密钥只允许一个 Panda Relay 在线实例；该会话约束由 Relay 执行，Sub2API 负责持久状态和 TTL。
- 未认证密钥按北京时间每天累计 300 秒，推送延迟 60 秒；认证后不限时且实时。
- 后台重新签发和客户端自助重新申请都会旋转哈希并增加 `key_version`；旧版本的计量请求应返回重新签发冲突。
- 管理员取消认证只切换试用规则，不删除密钥或历史审计。

## 已知未修复问题：自助重新申请编号不一致

`PandaLicenseService.Apply` 当前先随机生成 `NewLicenseID`，并用它生成 `PR-{编号}-{随机串}`。仓储层按设备查到已有记录后保留原数据库 `license_id`，只更新为新密钥哈希。因此返回密钥的内嵌编号可能不同于数据库编号。

影响：

- 完整密钥仍可激活，因为 `/activate` 按 SHA-256 哈希查询。
- 用户按密钥内嵌编号在后台搜索可能找不到记录。
- 不得擅自让已签发密钥失效。

修复要求：

1. 先在串行事务中确定设备实际使用的 `license_id`。
2. 再基于实际编号生成密钥和哈希并完成写入，避免服务层预生成编号与仓储决策分离。
3. 回归测试覆盖新设备、已有设备持当前密钥自助重新申请、错误当前密钥、哈希激活、返回编号一致及 `key_version` 只增加一次。
4. 部署前评估既有错号密钥的兼容性；默认继续按哈希接受，不自动轮换。

## 相关提交

| 提交 | 内容 |
| --- | --- |
| `37e781d8` | 设备密钥模型、接口、管理后台和迁移 |
| `facba5ee` | 认证时间类型修正 |
| `71b9a32f` | 运行日志、设备备注和前端页签 |
| `e2b3bcdb` | Panda 日志服务端二次脱敏 |
| `2260b584` | 固定日志表格布局，保留期改为 10 天 |
| `cc3a3ea7` | 运行日志保留期改为 3 天 |

## 验证命令

```powershell
cd H:\sub2api-main\sub2api\backend
go test ./internal/service ./internal/repository

cd ..\frontend
pnpm run lint:check
pnpm run typecheck
pnpm run test:run -- src/components/common/__tests__/DataTable.spec.ts
pnpm run build
```

Panda 相关改动至少覆盖 `panda_license`、`panda_relay_log` 和 `DataTable` 测试。迁移或仓储改动应补 PostgreSQL 集成测试；前端布局改动应检查桌面窄宽、宽屏和移动卡片视图。

## 部署约束

生产服务器严禁执行 `go build`、`pnpm build` 或 `docker build`，也不得上传完整源码。正确流程为：本地构建前端和 Linux/amd64 嵌入式二进制，本机 Docker 构建镜像并运行验证，`docker save` 后计算 SHA-256，再上传成品镜像包。服务器只校验、`docker load`、修改 Compose 覆盖镜像并重建 `sub2api`，PostgreSQL 和 Redis 不得重启。

部署验证完成后，删除服务器和本机的镜像传输包及临时构建目录；服务器保留上一镜像用于回滚。任何迁移前先创建数据库备份。详细命令和当前回滚镜像见 Panda Relay 仓库 `OPERATIONS_HANDOFF.md`。

## Desktop Authorization Deployment Record

- Date: 2026-07-22 (Asia/Shanghai)
- Sub2API commit: `66b74744`
- Image: `sub2api:blackjack-auth-66b74744`
- Verification: local Go tests, frontend lint/typecheck/build, Linux/amd64 image version check, container health, public `/health`, and public desktop registration validation all passed.
- Retention: the previous production image and a dated Compose override backup are retained for rollback; the upload archive and local temporary release directory are removed after verification.
- Known behavior: the desktop routes reuse the existing device-license administration workflow. A newly registered device remains blocked until an administrator approves it.
