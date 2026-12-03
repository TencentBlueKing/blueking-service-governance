# 用户资料集合索引

新增用户资料集合 `account_user_profiles`（`TenantScoped: true`），在 `bkms-server` 本地维护可信赖的用户资料快照（所属租户、时区等）。

## account_user_profiles

- `idx_username`（unique）
  蓝鲸用户名（`bk_username`）全局唯一，约束每个用户至多一条资料记录并防止同名用户归属到多个租户，同时支撑按用户名查询与更新（见 `design_notes/tenant_isolation.md` 7.1，对应外部全局唯一标识的唯一索引保持全局唯一，不加 `tenantID` 前缀）。
- `tenantID_1`
  租户集合标准索引（见 `design_notes/tenant_isolation.md` 7.1）。
