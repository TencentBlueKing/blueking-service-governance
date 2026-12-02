# 账密代码库索引

新增租户集合 `code_repositories`（`TenantScoped: true`），保存 bkms 登记的账密代码库，因此带 `tenantID_1`（见 `design_notes/tenant_isolation.md` 7.1）。

- `workspaceID_1_alias_1`（唯一）
  代码库别名在工作空间内唯一，保存时按工作空间与别名查询已有记录。工作空间 ID 全局唯一，不再加 `tenantID` 前缀。

只建索引，不迁移数据：蓝盾登记的代码库仍只保存在 `bkci_repositories`，不复制到 `code_repositories`。

down 只删除上述索引，不删除集合。
