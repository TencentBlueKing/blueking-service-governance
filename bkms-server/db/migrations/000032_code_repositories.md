# 000032 code_repositories

代码库改由 bkms 持有。

up：

1. 创建 `code_repositories` 索引：唯一 `workspaceID + alias`，普通 `tenantID`。
2. `bkci_repositories` 存量记录写入 `code_repositories`，代码源为 `TGit`，已存在的不覆盖。

代码库配置 `type` 的历史取值 `GitHub` 不做迁移：此前构建只会以蓝盾 Git + OAuth 方式创建代码库，
`GitHub` 实际与 `TGit` 的处理相同，读取时按默认代码源兼容（见 `sourcectl.Resolve`）。

down：删除 `code_repositories`。
