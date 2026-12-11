# 构建来源与构建配置拆分

一个应用从只能有一份构建配置，改为可以有多份。来源类型与代码库对应用的全部配置生效，从 `build_configs` 移到新集合 `build_sources`。整体设计见 `design_notes/multiple_build_configs.md`。

## 新增集合 `build_sources`

租户集合（`TenantScoped: true`），每个应用一条，保存来源类型、代码库（代码源、别名、地址）与默认配置 ID。

- `appID_1`（唯一）：每个应用只有一条构建来源。
- `tenantID_1`：租户集合统一带该索引（见 `design_notes/tenant_isolation.md` 7.1）。

## `build_configs` 变更

- 删除唯一索引 `appID_1`，新建普通索引 `appID_1` 与部分唯一索引 `appID_1_name_1`。后者只约束 `deleted: false` 的配置：配置只做软删除，删除后允许重建同名配置。
- 存量配置补上 `deleted: false`。`name`、`creator`、`updater` 不回填，保持为空。
- 删除已复制到 `build_sources` 的旧字段：`sourceType`、`codeRepo.type`、`codeRepo.repoAlias`、`codeRepo.repoURL`。删除后为空文档的 `codeRepo` 一并删除，否则会被读成非空的代码库构建配置。

## 数据迁移

up 通过聚合管道为每条 `build_configs` 生成一条 `build_sources`，复制租户、来源类型与代码库三个字段，`defaultConfigID` 取这条配置的 `_id`；`build_sources` 的 `_id` 由数据库新生成，按 `appID`（唯一索引）合并，与新建应用的来源一致。

迁移直接删除旧字段，旧版本代码读不到来源类型与代码库：迁移完成到旧 Pod 全部下线之间发起的构建与部署会失败，重试即可。发布完成后执行 `bkms-server check_build_sources --srvCfg <配置文件>` 排查旧 Pod 留下的问题数据，确认后加 `--fix` 修复。

## 回滚

down 把 `build_sources` 的来源类型与代码库写回默认配置，删除名称、删除标记、创建人、更新人字段，恢复 `appID_1` 唯一索引，最后删除 `build_sources`。

down 只适用于每个应用只有一份配置、且都有默认配置的阶段。已开放新增或删除配置时，需要先物理删除每个应用的非默认配置（含已软删除的），否则重建 `appID_1` 唯一索引会失败；没有默认配置的应用，来源类型与代码库无处写回，会随 `build_sources` 一起丢失。

旧版本二进制不认识本迁移，回滚时要先用本版本执行 `migrate down 1`，再回滚到旧版本。
