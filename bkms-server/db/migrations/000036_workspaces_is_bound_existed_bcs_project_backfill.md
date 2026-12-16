# 空间：回填 isBoundExistedBCSProject

## 背景

停用空间关联项目时，需要区分每个关联资源是创建空间时绑定的已有资源，还是随空间新建的，见 `pkg/core/workspace/statechange/linked_system_res.go` 的 `linkedSystemResOriginOf`：

- 蓝盾项目取 `bkSystems.isBoundExistedBKCIProject`；
- 容器项目取 `bkSystems.isBoundExistedBCSProject`；
- 监控空间与容器项目一一对应，来源随容器项目。

`isBoundExistedBCSProject` 是随停用空间一起新增的字段，之前创建的空间没有它，读出来是 `false`，容器项目和监控空间都会被当成「随空间新建」。这些空间创建时还没有独立 BCS 项目，容器项目直接复用蓝盾项目（`bkBcsProjectCode` 等于 `bkCIProjectID`），来源本应和蓝盾项目一致。绑定已有蓝盾项目的老空间因此出现「蓝盾是绑定已有、容器是随空间创建」的矛盾展示；有监控空间时，它也会被当成随空间新建而默认勾选停用，可能影响其他在用该项目的团队。

## 迁移语句说明

`up` 是一条 `update` 命令，`multi: true`。

**筛选条件 `q`**

```json
{ "bkSystems.isBoundExistedBCSProject": { "$exists": false } }
```

只处理还没有该字段的空间。新代码创建的空间总会写入该字段，一律跳过，迁移幂等。

**更新 `u`**

用聚合管道把 `isBoundExistedBKCIProject` 的值复制过来，缺失时取 `false`：

```json
{ "$set": { "bkSystems.isBoundExistedBCSProject": { "$ifNull": ["$bkSystems.isBoundExistedBKCIProject", false] } } }
```

- 未开启独立 BCS 项目的空间：容器项目就是蓝盾项目，复制后的值是正确的。
- 开启独立 BCS 项目、但创建于该字段之前的空间（如有）：独立模式下蓝盾项目总是新建，`isBoundExistedBKCIProject` 为 `false`，复制后仍为 `false`，与迁移前的读取结果相同。其中若有绑定了已有 BCS 项目的，本迁移无法识别，需人工核对后修正。

## down

no-op。回填后无法区分哪些值是迁移写入的、哪些是新代码写入的；而且缺字段与 `false` 的读取结果相同，对缺字段的老空间回滚也没有业务意义。

## 验证

迁移后在业务库执行：

```js
// 1. 不应再有缺少该字段的空间
db.workspaces.countDocuments({ "bkSystems.isBoundExistedBCSProject": { $exists: false } })

// 2. 容器项目复用蓝盾项目的空间，两个字段应一致
db.workspaces.find(
  {
    $expr: {
      $and: [
        { $eq: ["$bkSystems.bkBcsProjectCode", "$bkSystems.bkCIProjectID"] },
        { $ne: ["$bkSystems.isBoundExistedBCSProject", "$bkSystems.isBoundExistedBKCIProject"] }
      ]
    }
  },
  { id: 1, "bkSystems.bkCIProjectID": 1, "bkSystems.bkBcsProjectCode": 1 }
)
```

两条查询结果都应为空（第 1 条为 0）。
