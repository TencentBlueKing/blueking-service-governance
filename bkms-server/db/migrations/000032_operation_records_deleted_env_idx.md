# 已删除环境审计记录查询索引

操作审计列表展示环境名称与环境类别时，优先查询当前 `environments` 集合；若环境已被物理删除，
则从 `operation_records` 中回查对应环境的最新删除记录（`resourceType=env`、`operationType=delete`）
以恢复 `data.before` 中保存的环境展示名称和类别。

新增局部索引 `workspace_deleted_env_latest`：仅索引删除环境操作记录，按空间与环境名过滤，
以 `createdAt`、`_id` 倒序取最新一条，避免扫描审计集合和内存排序。

回滚仅删除此索引，不修改审计记录。
