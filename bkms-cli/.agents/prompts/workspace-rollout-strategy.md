# bkms-cli workspace rollout-strategy Reference

`bkms-cli workspace rollout-strategy` 用于查询工作空间可用的 rollout 策略（即平台页面中的「发布策略」，服务端 API 为 `release-strategies`）。rollout 策略在 CLI 中是只读的，仅提供 `list` 和 `get`，不支持创建、修改或删除；需要变更策略请到平台页面操作。内置策略所有空间可见，且不可修改、删除。

策略由若干批次组成：`target` 是本批“累计更新到”的实例数（如 `1`）或百分比（如 `25%`），`pauseMode` 为 `none`、`duration` 或 `permanent`；`duration` 时由 `pauseSeconds` 指定暂停时长。分批发布（`app deploy update` 的 `updateMode: Full`（镜像+配置）或 `Config`（仅配置）加上 `rollout.strategy`）使用这里的策略，`rollout.strategy` 可以直接填策略 ID 或名称；rollout 发起后的查询与控制见 [app-rollout.md](app-rollout.md)。

若已执行 `workspace set`，可省略 `--workspace`。

## 常用流程

查找可用策略，再查看某个策略的完整批次配置。

```bash
# 列出工作空间中的 rollout 策略（内置策略在前）
bkms-cli workspace rollout-strategy list

# 按名称过滤
bkms-cli workspace rollout-strategy list --keyword careful

# 按 ID 或精确名称查看完整策略
bkms-cli workspace rollout-strategy get careful-rollout
```

将策略用于分批发布。

```bash
# 1. 找到策略 ID 或名称
bkms-cli workspace rollout-strategy list -o 'jq=[.[] | {id, name}]'

# 2. 在分批发布 YAML 中填写 rollout.strategy（Full=镜像+配置，Config=仅配置）
# updateMode: Full
# imageTag: v1.1.0
# rollout:
#   strategy: careful-rollout
bkms-cli app deploy update --app myapp --env prod -f update-rollout.yaml
```

## list

列出工作空间可用的 rollout 策略，内置策略排在工作空间策略之前。`--keyword` 按名称做大小写不敏感的包含匹配。

默认表格只展示 ID、NAME、BUILTIN、BATCHES、PAUSES、DESCRIPTION；使用 `-o json`、`-o yaml` 或 `-o 'jq=<expr>'` 可获取服务端完整对象，包含每个批次的 `target` / `pauseMode` / `pauseSeconds`。

```bash
bkms-cli workspace rollout-strategy list
bkms-cli workspace rollout-strategy list --keyword careful
bkms-cli workspace rollout-strategy list -o json
bkms-cli workspace rollout-strategy list -o 'jq=[.[] | {id, name, batches}]'
```

## get

按 ID 或精确名称查询单个 rollout 策略，默认输出完整 YAML。

```bash
# 按 ID
bkms-cli workspace rollout-strategy get 66f1c2a4e4b0a1b2c3d4e5f6

# 按名称
bkms-cli workspace rollout-strategy get careful-rollout

# JSON 输出
bkms-cli workspace rollout-strategy get careful-rollout -o json

# 只看批次配置
bkms-cli workspace rollout-strategy get careful-rollout -o 'jq=.batches'
```

输入为 24 位十六进制策略 ID 时直接按 ID 查询详情；否则按名称精确匹配列表。均未命中时报错。
