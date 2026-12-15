# bkms-cli app rollout Reference

`bkms-cli app rollout` 用于查询和控制应用环境最近一次 rollout（分批/灰度发布，对应集群中的 Rollout 资源）。rollout 由 `bkms-cli app deploy update` 的 `updateMode: Full`（镜像+配置）或 `Config`（仅配置）加上 `rollout.strategy` 发起（见 [app-deploy.md](app-deploy.md)），服务端按 rollout 策略（见 [workspace-rollout-strategy.md](workspace-rollout-strategy.md)）逐批推进；本组命令只做一次性查询或提交一次手动操作，**不 watch、不轮询、不等待完成**。

每次只能指定一个环境：`--env` 必须是单个环境名，不支持逗号分隔多环境或 `--env-type`。所有子命令均支持 `--workspace`，已执行 `workspace set` 时可省略。

所有子命令都接受可选的 `--deploy-id`：提供时会先确认最新分批发布属于该部署记录，再查询或提交，避免误操作到之后新发起的发布；不提供时直接作用于最新分批发布。`--deploy-id` 是断言而不是选择器，命令始终只处理最新分批发布。脚本和自动化场景建议始终显式传入。

## 常用流程

提交分批发布后查询一次进度。提交命令会立即返回，不会等待发布完成。

```bash
# 发起分批发布（YAML 见 app deploy update）
bkms-cli app deploy update --app myapp --env prod -f update-rollout.yaml

# 查询最新分批发布状态
bkms-cli app rollout status --app myapp --env prod
```

暂停与继续。

```bash
# 当前批次更新中时，暂停在下一批开始前
bkms-cli app rollout pause --app myapp --env prod

# 已暂停（manual-paused / timed-paused）时继续
bkms-cli app rollout continue --app myapp --env prod
```

破坏性操作会先要求确认；非交互场景需显式加 `--yes`。

```bash
# 回退到上一批
bkms-cli app rollout backward --app myapp --env prod

# 跳过所有剩余批次
bkms-cli app rollout skip --app myapp --env prod --yes

# 回滚本次分批发布
bkms-cli app rollout rollback --app myapp --env prod --yes
```

锁定部署记录，避免操作到之后新发起的发布。

```bash
DEPLOY_ID=$(bkms-cli app rollout status --app myapp --env prod -o 'jq=.deployID')
bkms-cli app rollout rollback --app myapp --env prod --deploy-id "$DEPLOY_ID" --yes
```

## status

一次性读取最新分批发布状态并退出。没有进行中的分批发布时打印提示并以 0 退出；`-o json` 等结构化输出则为 `null`。

默认表格输出包括应用/环境/部署记录/状态、策略名称与批次数、新旧镜像、已更新实例数、暂停时间，以及批次表和 Pod 分布。批次表的 `TARGET`、`PAUSE` 直接来自策略快照，CLI 不自行换算实例比例。是否分批发布只看进度接口是否有数据，不依赖策略 ID；需要查看策略是否为内置策略时，可用 `workspace rollout-strategy get <strategyID>` 查询其 `isBuiltin` 字段。

`--deploy-id` 提供时，若存在最新分批发布但不是该部署记录，命令报错，不会输出其他发布；没有进行中的分批发布时仍按上面的空结果处理。

```bash
# 查询状态
bkms-cli app rollout status --app myapp --env prod

# JSON 输出（便于脚本处理）
bkms-cli app rollout status --app myapp --env prod -o json

# 断言最新发布是某个部署记录
bkms-cli app rollout status --app myapp --env prod --deploy-id deploy-123
```

批次状态包括 `completed`、`pending`、`updating`、`timed-paused`、`manual-paused`、`canceled`、`failed`；部署记录状态包括 `deploying`、`deployed`、`rolled-back`、`failed`。CLI 不计算当前允许的操作；操作命令直接提交请求，由服务端校验当前状态是否允许该操作，不允许时返回错误。

## continue

继续一个已暂停的分批发布。提交一次后立即返回；处于 `manual-paused` 或 `timed-paused` 的批次会继续推进。

```bash
bkms-cli app rollout continue --app myapp --env prod
```

## pause

在当前批次完成后、下一批开始前暂停。当前批次中正在更新的实例会继续更新到目标版本。提交一次后立即返回。

```bash
bkms-cli app rollout pause --app myapp --env prod
```

## backward

回退到上一批，**发布仍在进行**：当前批次已更新的实例恢复为旧镜像，并重新执行上一批的暂停策略；之后仍可 `continue` / `pause` / `skip` / `rollback`。第一批时不允许回退。与 `rollback` 的区别：`backward` 只退一批，`rollback` 会结束本次发布。属于破坏性操作，交互式终端会要求输入确认；非终端环境（脚本、CI）必须显式加 `--yes`。当前状态不允许该操作时，服务端会返回错误。

```bash
bkms-cli app rollout backward --app myapp --env prod
bkms-cli app rollout backward --app myapp --env prod --yes
```

## skip

跳过所有剩余批次：剩余实例直接更新到新版本，不再暂停。属于破坏性操作，确认规则同 `backward`。

```bash
bkms-cli app rollout skip --app myapp --env prod
bkms-cli app rollout skip --app myapp --env prod --yes
```

## rollback

完全回滚并**结束本次发布**：所有实例恢复为旧镜像，本次 rollout 不再接受 `continue` / `pause` / `backward` / `skip` / `rollback`。工作负载 spec 和镜像仍保持新版本，之后再次部署会从新镜像开始；再次分批发布时必须使用与本次相同的批次，或去掉 `rollout` 块一次更新全部实例，否则服务端返回 400。属于破坏性操作，确认规则同 `backward`。

```bash
bkms-cli app rollout rollback --app myapp --env prod
bkms-cli app rollout rollback --app myapp --env prod --yes
```
