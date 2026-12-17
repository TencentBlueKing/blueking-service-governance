# 平台管理员绑定回填 tenantID

## 背景

`plat_admin_role_bindings` 保持全局集合（非 `TenantScoped`）：鉴权仍按 `username`（`bk_username`）跨租户命中。

多租户下不同租户的 `bk_username` 不同，列表若返回全量，当前租户的姓名组件解不出其他租户的 ID。因此绑定增加业务字段 `tenantID`（添加时所在租户），列表只返回当前请求租户的记录。

## up

1. 对缺少或空的 `tenantID` 的绑定，按 `username` `$lookup` `account_user_profiles`，把资料里的 `tenantID` 写回；对不上资料的绑定保持缺字段，列表不会展示，鉴权仍按 `username` 生效。
2. 新建普通索引 `tenantID_1`，供列表按租户筛选。

## down

删除 `tenantID_1`，再 `$unset` 全部 `tenantID`。无法区分迁移写入与新代码写入的值。

## 验证

```js
// 能在用户资料中找到的绑定都应有 tenantID
db.plat_admin_role_bindings.aggregate([
  {
    $lookup: {
      from: "account_user_profiles",
      localField: "username",
      foreignField: "username",
      as: "profiles",
    },
  },
  {
    $match: {
      profiles: { $ne: [] },
      $or: [{ tenantID: { $exists: false } }, { tenantID: "" }],
    },
  },
])

db.plat_admin_role_bindings.getIndexes()
```

第一条应为空；索引中应包含 `tenantID_1`。
