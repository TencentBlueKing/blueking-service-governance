# 构建、制品与部署关联构建配置

本迁移为 `build_records` 回填存量默认构建配置标识与当时名称，并为三个集合补上按配置筛选所需的普通索引：

- `build_records.appID_1_buildConfigID_1`
- `app_model_deploy_records.appID_1_buildConfigID_1`
- `image_snapshots.repoKey_1_buildConfigID_1`

## up

- 只回填 `build_records`
- 通过 `appID` 关联 `build_sources.defaultConfigID` 与 `build_configs.name`
- 仅处理 `buildConfigID` 尚不存在的构建记录
- 当应用没有默认配置（`defaultConfigID` 为空）时，`buildConfigID` 与 `buildConfigName` 都通过 `$$REMOVE` 保持不落库
- 不回填 `image_snapshots` 与 `app_model_deploy_records` 的数据

## 发布顺序

1. 先执行 `migrate up`（或 `migrate up 1`）应用本迁移
2. 再执行 `bkms-server backfill_image_snapshot_build_configs --srvCfg <配置文件>` 回填命中的镜像快照

## down

- 删除 `build_records.buildConfigID`
- 删除 `build_records.buildConfigName`
- 删除 `image_snapshots.buildConfigID`
- 删除 `app_model_deploy_records.buildConfigID`
- 删除本迁移创建的三个索引

## 回滚顺序

1. 先使用**本版本二进制**执行 `bkms-server migrate down 1 --srvCfg <配置文件>`
2. 再回滚到旧版本二进制

旧版本不认识这些新字段与索引，因此不能直接回滚旧二进制。
