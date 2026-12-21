# 000037_build_record_build_config

为构建记录增加构建配置关联索引并回填存量数据的 `buildConfigID`：

1. 在 `build_records` 集合上创建两个索引：
   - `appID_1_buildConfigID_1_createdAt_-1`：支持构建记录列表按构建配置筛选并按创建时间倒序分页；
   - `appID_1_status_1_imageDigest_1_endedAt_-1`：支持按应用 + 成功状态 + digest 查最新构建记录（用于镜像制品关联构建配置）。
2. 为尚未写入 `buildConfigID` 的存量 `build_records` 回填所属应用当前 `build_sources.defaultConfigID`；若应用无默认配置则保持未设置。仅存 ID，不冗余名称快照。

回滚（down）会移除 `build_records.buildConfigID` 字段并删除上述两个索引。
