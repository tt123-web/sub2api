# Agent Instructions

## Panda Relay 集成

修改设备密钥、Panda 内部接口、运行日志、后台“设备密钥”页面或相关迁移前，必须完整阅读 `docs/PANDA_RELAY_INTEGRATION.md`，并同步核对 Panda Relay 仓库的 `OPERATIONS_HANDOFF.md`。

- Sub2API 禁止在生产服务器构建。只能上传本机构建、运行并校验过的成品镜像；服务器只执行哈希校验、`docker load` 和应用容器替换。
- `deploy/docker-stage/` 是既有未跟踪目录，不删除、不覆盖、不提交。
- 不得提交或记录服务 Token、完整设备密钥、设备标识、账号标识、Cookie、生产 `.env` 或数据库凭据。
- 保持 handler、service、repository、migration、frontend API/View/i18n 的边界，不把 Panda 专用逻辑扩散到通用模块。
- 修改后至少运行文档列出的 Panda 定向 Go 测试、前端测试、类型检查和正式构建。

## 交接维护

每次 Panda 集成部署后，更新集成文档中的提交、镜像、验证日期、保留期和已知问题。以现场检查为准，不把历史记录当作当前运行状态。
