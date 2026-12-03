# 分批发布

分批发布让 appmodel 应用部署新版本时支持按自定义策略，逐批替换实例，每批之间可以暂停、人工确认，出问题时回滚。

平台**不自己实现分批逻辑**，而是依赖 BCS Kourse 的 Rollout 控制器（`bcs-kourse-rollout`）：平台把用户选择的发布策略翻译成 Rollout CR 下发到集群，由控制器按批次调整 GameDeployment 的 `partition` 来推进实例更新(**和现在平台灰度发布的逻辑类似**)；平台通过读取 Rollout 的 status 判断进度，通过修改 status 子资源实现继续、暂停、跳过、回滚等人工干预。

## 1. 整体方案

| 职责 | 平台（bkms-server） | Kourse Rollout 控制器 |
|------|------|------|
| 批次节奏 | 空间级发布策略的增删改查 | — |
| 下发 | 策略 → Rollout CR，与主工作负载同名、同命名空间 | — |
| 批次推进 | — | 按 `steps` 调整 GameDeployment `partition`，处理暂停 |
| 人工干预 | 校验前置条件后修改 Rollout status 子资源 | 响应 `paused`、`currentStepIndex` 的变化 |
| 进度与终态 | 轮询任务读取 Rollout + GameDeployment 状态，写入部署记录 | 维护 Rollout status |
| 冲突拦截 | 分批发布中拒绝实例更新、扩缩容等操作，新部署会终止进行中的分批发布 | — |

```
用户选择策略部署
  → 平台生成 Rollout CR 并下发
  → 平台更新 GameDeployment（webhook 注入 partition = replicas，新版本 Pod 暂不创建）
  → 控制器逐批降低 partition，按策略暂停
  → 平台轮询 Rollout / GameDeployment，写入部署记录的 batchProgress
  → 用户查看进度，继续 / 暂停 / 回退 / 跳过 / 回滚（平台修改 Rollout status）
  → Rollout 进入 Healthy 且工作负载已是新版本 → 部署记录置为 deployed
    或回滚完成 → 部署记录置为 rolled-back
```

## 2. 一期功能范围

| 功能 | 说明 | 状态 |
|------|------|------|
| 公共模型与 Rollout 封装 | 发布策略存储、部署记录扩展字段、Rollout CR 生成 / 读写 / status 修改与解析、状态判定 | 已完成 |
| 发布策略增删改查 | 空间级自定义策略，空间下所有应用可选用；权限同空间设置 | 已完成 |
| 按策略分批部署 | 部署接口新增可选的 `releaseStrategyID`，传入时下发 Rollout 并分批更新 | 已完成 |
| 全量部署清理 | 不传策略时，先删除遗留的 Rollout CR 和 `rollout` 标签，再一次更新全部实例；实例更新（全量 / 灰度）修改镜像前同样清理 | 已完成 |
| 进度同步与查询 | 部署轮询任务同步 Rollout 状态到部署记录；进度查询接口只读库 | 已完成 |
| 终态判定 | 已部署 / 已回滚；分批发布记录不受轮询超时限制 | 已完成 |
| 手动操作 | 继续、暂停、回退上一批、跳过剩余批次、回滚 | 已完成 |
| 冲突拦截 | 分批发布中拒绝实例更新、删除实例、手动扩缩容；新部署与下架不拦截 | 已完成 |
| 审计 | 策略增删改、分批部署、手动操作写入空间操作记录 | 已完成 |

一期**不包含**：

- 流量调整(涉及北极星的流量权重调整)。
- 批次后置检查（hook）、失败自动回滚。

## 3. 数据模型

### 3.1 发布策略

集合 `release_strategies`，归属空间，`(workspaceID, name)` 唯一。

| 字段 | 说明 |
|------|------|
| `name` / `description` | 名称去掉首尾空白后 1 ~ 64 字符，空间内唯一；描述不超过 200 字符 |
| `batches` | 至少 1 个批次，不设上限 |
| `batches[].target` | 本批**累计更新到**的实例数：正整数（如 `"1"`）或百分比（`1%` ~ `100%`），每批可独立选择单位 |
| `batches[].pauseMode` | 本批完成后的暂停方式：`none` 不暂停 / `duration` 定时暂停 / `permanent` 永久暂停（需人工继续） |
| `batches[].pauseSeconds` | 仅 `duration` 时有效，至少 1 秒，不设上限 |

字段取值范围由接口层校验；`ParseBatchTarget` 负责目标值格式校验，生成 Rollout 时复用。

`pauseSeconds` 只设下限：Rollout CRD 中 `pause.duration` 只是字符串，没有范围约束。已在测试集群上验证 `30s`、`1s` 都按时自动进入下一批。0 秒与不暂停等价，因此下限为 1 秒。

#### 平台内置策略

除空间自定义策略外，还有 3 条平台内置策略，定义为代码常量（`releasestrategy/builtin.go`），不入库：

| ID | 名称 | 批次（累计目标 / 本批完成后暂停） |
|------|------|------|
| `000000000000000000000003` | 分三批灰度(1个,50%,全量) | `1` / 永久 → `50%` / 30 秒 → `100%` / 不暂停 |
| `000000000000000000000004` | 分四批灰度(1个,33%,66%,全量) | `1` / 永久 → `33%` / 30 秒 → `66%` / 30 秒 → `100%` / 不暂停 |
| `000000000000000000000005` | 分五批灰度(1个,25%,50%,75%,全量) | `1` / 永久 → `25%` / 30 秒 → `50%` / 30 秒 → `75%` / 30 秒 → `100%` / 不暂停 |

- 所有空间可见，只读：修改、删除返回 `ErrBuiltinStrategyReadOnly`（`INVALID_REQUEST`）。自定义策略不能与内置策略重名。
- ID 仍是 ObjectID 格式，只有最后一个字节非 0（取值为批次数）。生成的 ObjectID 前 4 字节是创建时间，不会与之冲突，因此 URI 校验、部署快照都不需要区分两类策略。
- ID 是部署请求和部署快照引用的契约，发布后不能修改或复用。调整批次内容时直接改代码、保持 ID 不变：之后发起的部署使用新内容，已发起的部署以快照为准。
- `GetStrategy` 先查内置策略，再查空间策略；`ListStrategies` 先返回内置策略（按批次数升序），再返回空间策略（按创建时间升序）。返回的内置策略副本的 `WorkspaceID` 填为查询所在的空间，常量本身不属于任何空间。
- 不产生策略审计记录（内置策略没有增删改）。部署审计中已带策略 ID 和名称。

### 3.2 部署记录扩展

| 字段 | 说明 |
|------|------|
| `releaseMode` | `all` 一次更新全部 / `canary` 按策略分批。存量记录没有该字段，读取时通过 `GetReleaseMode()` 视为 `all`，无需迁移 |
| `releaseStrategy` | 发起时的策略快照（ID、名称、批次）。策略之后被修改或删除，进度查询仍以快照为准 |
| `batchProgress` | 轮询任务写入的进度：当前批次序号（缺失为 `nil`，与第一批的 `0` 区分）、批次状态、Rollout 原始 phase 与提示、暂停开始时间、已更新 / 总实例数、新旧镜像 |
| `status` | 新增 `rolled-back`，属于终态（`IsStable()` 为真） |

`Record.IsBatchReleasing()`：发布方式为 `canary` 且状态为 `deploying` 时视为"分批发布中"。冲突拦截和手动操作都以环境 / 泳道的**最新部署记录**为准，不实时请求集群。

`rolled-back` 的语义：Pod 已全部恢复旧版本，但工作负载 spec 和部署记录中的镜像**仍是本次部署的新版本**（见 4.6）。工作负载仍在运行，所以 `HasActiveDeployments` 把它算作活跃部署。

## 4. 与 Rollout 的交互

### 4.1 生成 Rollout CR

`BuildManifest` 由主工作负载和策略批次生成 CR：

- 主工作负载必须是 GameDeployment，否则返回 `ErrWorkloadNotSupported`。
- CR 与主工作负载同名，`spec.objectRef.workloadRef` 指向它。
- 批次目标原样写入 `steps[].replicas`，**百分比不换算为个数**，由 Kourse 按实际副本数计算。测试集群实测为向上取整（4 副本时 33% → 2 个、66% → 3 个）。累计数与上一批相同时形成“空批次”：不更新实例，但仍会执行本批的暂停（例如 1 副本使用“分三批灰度”时，第 2 批多等 30 秒）。一期不处理空批次，因为副本数在发布过程中可能变化，而部署快照应与策略保持一致。
- 暂停方式映射：

| pauseMode | 暂停方式 | `steps[].pause` |
|------|------|------|
| `none` | 本批完成后不暂停，直接进入下一批 | 不写 |
| `duration` | 定时暂停，到期后自动进入下一批 | `{duration: "<秒数>s"}` |
| `permanent` | 永久暂停，需人工继续 | `{}` |

示例：策略 [1 个 / 永久暂停，50% / 不暂停，80% / 定时 1800 秒] 生成：

```yaml
apiVersion: tkex.tencent.com/v1alpha1
kind: Rollout
metadata:
  name: demo            # 与主工作负载同名
spec:
  type: Canary
  failurePolicy: Present
  objectRef:
    workloadRef:
      apiVersion: tkex.tencent.com/v1alpha1
      kind: GameDeployment
      name: demo
  steps:
    - replicas: 1
      pause: {}
    - replicas: "50%"
    - replicas: "80%"
      pause:
        duration: 1800s
```

### 4.2 下发

**顺序很关键**。GameDeployment 的 pod template 变化时，Kourse 的 mutating webhook 会查找同命名空间中 `workloadRef` 指向它的 Rollout：找到才注入 `partition = replicas`（新版本 Pod 暂不创建）；找不到就直接放行，GameDeployment 按自身策略**整批更新**。webhook 与控制器共用同一个缓存，Rollout 刚创建时缓存可能还没同步。

整批更新后 Rollout 照样会走到 `Healthy`，从 Rollout status 上看不出没有分批。因此分批部署按以下顺序执行：

1. Apply Rollout CR（`RolloutClient.Apply`，Server-Side Apply）。
2. 等待控制器调谐过该 Rollout 的当前 spec：
   - Rollout `status.workloadRevision` 已写入，说明缓存中已有该 Rollout；
   - 如果本次修改了已有 Rollout 的 spec（Apply 前后 `metadata.generation` 不同），还要等 `status.rolloutRevision` 离开 Apply 前的值。上一轮遗留的 Rollout 早已写入 `workloadRevision`，单看它会立即返回。控制器若先看到工作负载版本变化，会按**旧批次**开始一轮，随后发现 spec 变化再从第 0 批重来，旧批次已更新的实例会被白白更新一次再退回（已在集群中复现）。
3. 更新 GameDeployment，并为其加上标签 `rollout: "true"`。控制器检查该标签，缺失时会直接放开 partition 整批更新（见 4.4）。
4. 校验 GameDeployment `spec.updateStrategy.partition == replicas`，确认 webhook 已注入；不满足时部署记录置为失败，不能当作分批发布继续轮询。

GameDeployment 首次创建时没有旧版本实例，无需分批：仍先下发 Rollout、带上标签，但跳过第 2、4 步（Rollout 指向不存在的工作负载时控制器不会写入 `workloadRevision`）。

**全量部署清理**：不传策略时，如果主工作负载存在同名 Rollout CR 或 `rollout` 标签，先删除 CR（CR 不存在或集群未安装 CRD 都视为没有遗留）并等待删除完成、移除标签，再走现有部署流程。否则遗留的 Rollout 会继续按旧策略分批。删除失败时整个部署失败，不更新工作负载。

**资源追踪**：Rollout 不写入部署记录的 `ResourceKeys`（其删除必须先于工作负载更新，通用的过期资源删除在更新之后执行），因此单独处理：分批部署时 Rollout CR 写入资源清单快照；下架时先删除与主工作负载同名的 Rollout，不以最新记录的发布方式判断（全量实例更新生成的新记录不带发布方式）。

**审计**：一次分批发布写两条空间操作记录（`deploy` / `app`，attribute 均为 `releaseStrategy`，extras 均含 `deployID`、策略 ID 与名称），通过 `deployID` 关联：

- 下发记录：下发成功时写入，结果为成功，表示"已发起"。分批发布可能长期暂停，不能等到终态才留痕。
- 终态记录：轮询任务进入终态时写入，extras 另含终态 `status`。`deployed` 与 `rolled-back` 记为成功（回滚是用户操作的结果，不是故障），其余终态（`polling-broken`、因有更新的部署而取消的 `canceled` 等）记为失败。

一次更新全部的部署只写终态记录，不带 attribute 与 extras，保持原有行为。

**上一次发布未结束时再次分批部署**：遗留的 Rollout phase 不为空也不是 `Healthy`（发布中、暂停中、`UpdatingPrimary` / `CleaningCanary`、回滚后的 `RollbackCompleted`）时，本次只能沿用它的批次，即 Rollout spec 必须不变，否则返回 `ErrStrategyChangeNotAllowed`（400 `INVALID_REQUEST`），提示沿用相同批次或改为一次更新全部。要换批次，需要先让发布结束（继续或跳过剩余批次），或者做一次全量部署。`RollbackCompleted` 会一直保持到下一次发布，所以回滚后的下一次分批部署也只能沿用原来的批次。

- 原因：此时工作负载的目标版本还是上一次发布的版本，而 Rollout spec 和 Pod 模板不能同时修改。先改 spec，控制器会抢在平台更新工作负载之前，按新批次从第 0 批重新发布上一次的版本（回滚后会重新发布被回滚的版本）；先改工作负载，控制器会按旧批次开始一轮，看到新 spec 后再从第 0 批重来。
- spec 不变时，照常走上面的顺序：Rollout 原样保留（Apply 只更新部署 ID 注解，generation 不变，不用等 `rolloutRevision`），webhook 照常注入 `partition = replicas` 和主工作负载标记，控制器看到工作负载版本变化后从第 0 批发布本次的版本（见 4.4 第 2 条，回滚后的 `-1` 同样被重置）。
- 比较的是整个 spec 序列化后的结果，与控制器计算 `rolloutRevision` 时一致。同一个策略 ID 但批次被修改过，同样视为换了批次。
- `Deployer.Deploy` 在创建部署记录之前调用 `CheckStrategy`，被拒绝的部署不留下记录；`rolloutManager.Apply` 下发前再校验一次，防止两次部署并发。工作负载不存在时按首次创建处理，不限制。

之前的做法是删除 Rollout、平台写入 `partition = replicas`、更新工作负载后再重新下发 Rollout。这条路径绕过了 webhook，工作负载缺少 `io.tencent.bcs.dev/rollout-name` 注解，而带 finalizer 的 Kourse 在删除 Rollout 时还会清掉这个注解，导致发布结束时永久卡在 `CleaningCanary`。删除 Rollout 时 finalizer 还会放开 partition，被回滚的版本可能在平台更新工作负载之前开始发布。现在已经去掉这条路径。

### 4.3 读取 status

`ParseStatus` 解析以下字段，字段缺失时为零值：

| 字段 | 含义 |
|------|------|
| `status.phase` | 整体阶段，取值和流转见 4.4 |
| `status.message` | 整体提示 |
| `status.paused` | 字符串：`true` 暂停在当前批次 / `false` / `temporary` 定时暂停中 / `manually` 立即冻结所有动作 |
| `status.workloadRevision` | Rollout 正在跟踪的工作负载版本，格式与 GameDeployment `status.updateRevision` 相同（`<name>-<hash>`），可直接逐字比较 |
| `status.rolloutRevision` | 控制器已观察到的 Rollout spec 的哈希，spec 相同则取值相同。修改 spec 后，该值变化说明控制器已看到新 spec |
| `status.stepStatus.currentStepIndex` | 当前批次序号，从 0 开始；`-1` 表示回滚。批次全部走完后整个 `stepStatus` 被清成 `{}`，该字段不存在，解析为 `nil`，**必须和 0 区分** |
| `status.stepStatus.currentStepPhase` | 当前批次阶段：`ScalingReplicas` 更新本批实例 / `PausedTemporarily` / `PausedPermanently` / `PausedManually` / `Error`。两批之间为空；回滚后不清理，残留回滚前的值 |
| `status.stepStatus.message` | 当前批次提示，批次出错时的原因写在这里 |
| `status.stepStatus.pauseStartTime` | 当前批次暂停开始时间 |


### 4.4 Rollout 控制器的行为

控制器每次调谐按以下顺序检查，前一步命中即返回：

1. `paused=manually`：什么都不做，`currentStepPhase` 置为 `PausedManually`。
2. 工作负载版本变化（`workloadRevision` 不等于 GameDeployment 的 `updateRevision`）：开始新一轮发布，见下方流转。
3. Rollout spec 变化（`rolloutRevision` 与当前 spec 的哈希不同）：清理灰度资源，从第 0 批重新开始，并更新 `rolloutRevision`。没有进行中的发布（`Healthy`）时只更新 `rolloutRevision`。
4. 检查 GameDeployment 状态：

| 条件（按顺序） | Rollout 行为 |
|------|------|
| 不存在 / 删除中 | 清理后置为 `Healthy` |
| 缺少标签 `rollout: "true"` | 放开 partition，**直接整批更新**并进入 `Healthy` |
| `generation != observedGeneration` | 跳过本次调谐 |
| 所有实例已是 `updateRevision` 且就绪 | 发布结束，见下方流转 |
| 设置了 partition 且 `currentRevision != updateRevision` | 继续推进批次 |
| 其他 | 跳过本次调谐 |

5. 推进批次：先判断回滚（`currentStepIndex < 0`），再按当前批次调整 `partition = replicas - 本批目标数`，本批 Pod 就绪后按策略暂停或进入下一批；序号等于批次总数时放开全部实例。

一轮分批发布的 phase 流转：

```
（工作负载版本变化）
CleaningCanary    清理上一轮灰度资源，workloadRevision 仍为旧值
  → Running         workloadRevision 切为新值，currentStepIndex 从 0 开始逐批推进，可能暂停
  → UpdatingPrimary 所有批次走完（或跳过），放开 partition 更新剩余实例，stepStatus = {}
  → CleaningCanary  所有实例已更新就绪，清理灰度资源，workloadRevision 为新值
  → Healthy
```

需要注意的点：

- `CleaningCanary` 在开头和结尾**各出现一次**，不能理解为"已是目标版本"。
- `workloadRevision` 在发布**开始**时就切到新值，不是结束时。
- `Healthy` 表示"没有进行中的发布"。Rollout 刚创建、工作负载还没更新时也是 `Healthy`。
- Rollout 首次调谐时直接取当前 `updateRevision`，不会触发一轮发布。这就是 4.2 要求先建 Rollout、后改工作负载的原因。
- 批次出错（调整副本失败、批次序号越界等）时 phase 仍为 `Running`，`currentStepPhase=Error`，控制器持续重试。
- `Terminating`、`RollbackPrevious`、`RollbackInPresent` 等 phase 只在 hook 失败时出现，平台不配置 hook，不会遇到。

### 4.5 批次状态与发布完成的判定

`Status.BatchPhase(workload)` 把 Rollout status 和 GameDeployment 快照映射为批次状态，按以下顺序判断：

| 顺序 | 条件 | 批次状态 |
|------|------|------|
| 1 | `currentStepIndex < 0` | `updating`（回滚中）。回滚后步骤阶段不清理，最先判断，不依赖后续规则对残留值的处理 |
| 2 | phase 为 `UpdatingPrimary` 或 `CleaningCanary` | `updating` |
| 3 | phase 为 `Healthy`，`workloadRevision` 等于 GameDeployment `updateRevision`，且 GameDeployment 已观察到最新 generation、所有实例已更新并就绪 | `completed` |
| 4 | phase 为 `Healthy` 的其他情况（如 Rollout 刚创建、工作负载尚未更新） | `pending` |
| 5 | `paused` 为 `true` / `manually` | `manual-paused` |
| 6 | `paused` 为 `temporary` | `timed-paused` |
| 7 | 步骤阶段为空（两批之间） | `pending` |
| 8 | 其他（`ScalingReplicas`、`Error`、`paused=false` 时残留的暂停类步骤阶段等） | `updating`；`Error` 时进度提示取 `stepStatus.message` |

第 3 条中 GameDeployment 的检查不能省：`workloadRevision` 在发布开始时就已是新值；缺少 `rollout` 标签时 Kourse 也会直接进入 `Healthy`。

第 5、6 条只看 `paused`，不看步骤阶段：Kourse 进入暂停时总是同时写入 `paused`（`true` / `temporary`）与步骤阶段（`PausedPermanently` / `PausedTemporarily`），见 `reconcilePause`；而继续、跳过、回退等手动操作只把 `paused` 改为 `false`，步骤阶段要等 Kourse 处理后才更新。`paused=false` 时残留的暂停类步骤阶段表示操作已提交、等待 Kourse 执行，按第 8 条视为更新中，不能显示成"等待人工确认"。手动操作的前置条件同样据此判断，Kourse 处理前再次"继续"会被拒绝。

批次状态为 `completed` 时，部署记录置为 `deployed`。

### 4.6 手动操作

手动操作通过 Merge Patch 修改 Rollout 的 **status 子资源**（`RolloutClient.UpdateStatus`）。`Status.ActionPatch(action, batchCount)` 负责校验前置条件并给出要修改的内容：

| 操作 | 前置条件 | 修改 status | 效果 |
|------|------|------|------|
| 继续 `continue` | 暂停中（手动 / 永久 / 定时） | `paused: "false"` | 进入下一批；定时暂停中执行则提前进入下一批 |
| 暂停 `pause` | 未暂停 | `paused: "true"` | 不再进入下一批，本批已开始更新的实例继续完成 |
| 回退上一批 `backward` | 当前批次序号 ≥ 1 | `paused: "false"`，`currentStepIndex` 减 1，`pauseStartTime: null` | 多出的新版本 Pod 退回旧版本，按上一批策略重新执行（清空 `pauseStartTime` 避免被 Kourse 当成已暂停过而直接跳回下一批） |
| 跳过剩余批次 `skip` | — | `paused: "false"`，`currentStepIndex` = 批次总数 | 放开 partition，所有实例更新为新版本，最终进入 `Healthy` |
| 回滚 `rollback` | — | `paused: "false"`，`currentStepIndex: -1` | 所有 Pod 恢复旧版本 |

所有操作都要求 Rollout 处于 `Running` 且批次序号在 `[0, 批次总数)` 内，否则返回 `ErrActionNotAllowed`，错误信息中带有面向用户的原因（如 `current batch is not paused`）与 Rollout 当前状态。

**接口**：`POST /apps/:appID/envs/:envName/batch-release/operations`，请求体 `{trafficLaneName, action}`，权限与部署相同（应用编辑 + 环境部署）。`appmodel.OperateBatchRelease` 的处理顺序：

1. 读取环境 / 泳道的最新部署记录，不是"分批发布中"时返回 `ErrNoBatchReleaseInProgress`，不请求集群；
2. 读取与主工作负载同名的 Rollout，确认它的注解 `bkms.tencent.com/deploy-id` 等于最新部署记录的 ID，否则返回 `ErrReleaseSwitching`（HTTP 409，`ABORTED`），见下文；
3. 按 Rollout 的**实时 status** 调用 `ActionPatch` 校验前置条件。不使用部署记录中的进度：进度由轮询写入，可能落后一个周期（如定时暂停已到期、控制器已进入下一批）；
4. `UpdateStatus` 修改 status 子资源，Merge Patch 中带上第 2 步读到的 `metadata.resourceVersion`（乐观锁）。读取之后 Rollout 又被修改过（控制器推进了批次、其他用户的操作、对象被删除重建）时 apiserver 返回 409，映射为 `ErrRolloutChanged`（HTTP 409，`ABORTED`），提示刷新后重试。不自动重试：patch 是按读取时的状态算出的，例如回退上一批写入的是绝对序号，控制器已进入下一批时重试会回退两批。Rollout 不存在时返回 `ErrRolloutNotFound`，其他集群错误原样透传。

**Rollout 与部署记录的绑定**：分批发布进行中允许再次部署，而部署记录先于 Rollout 切换——从创建新记录到 Apply 新 Rollout 之间（同步镜像拉取凭证、下发额外资源），集群中仍是上一次发布的 Rollout。此时如果只看最新记录，会把操作关联到新发布，审计也会关联到新发布。因此部署时在 `applyMainWorkload` 中给 Rollout 打上本次的部署 ID（manifest 在创建部署记录之前生成，拿不到 ID），手动操作发现不一致时拒绝，提示稍后重试。

部署 ID 注解在 Apply 时就会切换，而工作负载要等控制器调谐后才更新，中间有几秒的窗口：

- 上一轮已结束时，Rollout 尚未进入 `Running`，`ActionPatch` 本就会拒绝。
- 上一轮未结束时（只能沿用相同批次，见 4.2），手动操作会作用在上一轮的发布上，例如 `continue` 推进的是旧版本。批次数相同，不会写入越界的序号；工作负载更新后控制器从第 0 批重新开始，影响限于这几秒，不另做处理。

读取进度（轮询任务与进度查询接口）则必须覆盖这个窗口：此时 Rollout 已带上新部署 ID，状态仍是上一轮结束后的 `Healthy`，工作负载尚未更新、旧版本实例全部就绪，按 4.5 第 3 条会判为 `completed`，把刚开始的发布误报为已部署。因此读取进度时同时校验主工作负载的部署 ID 注解（`injectDeployID` 写入，`upsertWorkload` 之后才变为新 ID），两者都属于该记录才计算进度，见 5.1、5.2。工作负载更新后、控制器观察到新 generation 前的滞后由 `IsUpdated` 的 generation 判断覆盖。

操作成功后写一条空间操作记录（resource 为 `app`，attribute 为 `batchRelease`，extras 含 `trafficLaneName`、`deployID`、策略 ID 与名称），操作类型为 `continue` / `pause` / `backward` / `skip` / `rollback`；前置条件不满足等失败情况不写记录。部署记录的进度不在操作时更新，由下一个轮询周期同步；进度查询接口在分批发布中实时读取集群，操作后即可看到最新状态（见 5.2）。

**回滚的语义与判定**

回滚是 Kourse 的"完全回滚"：控制器把 partition 恢复为副本数，已更新的 Pod 退回旧版本（`currentRevision`）。**工作负载 spec 和 `updateRevision` 仍是新版本**，只有 Pod 是旧版本。部署记录因此置为 `rolled-back`，镜像字段保留新镜像。

控制器一收到回滚就把 phase 置为 `RollbackCompleted`，并且在回滚的 Pod 就绪之前就提示"rolled back successfully"，所以不能以 phase 或提示作为完成依据。`Status.IsRolledBack(workload)` 要求同时满足：

- Rollout phase 为 `RollbackCompleted`，且 `currentStepIndex < 0`；
- GameDeployment 已观察到最新 generation；
- `updatedReplicas == 0`，且 `replicas`、`readyReplicas` 都等于 `spec.replicas`。

满足后部署记录置为 `rolled-back`。回滚后 Rollout 保持该状态，直到下一次工作负载版本变化。

## 5. 进度同步与冲突拦截

### 5.1 进度同步

复用现有部署轮询任务（`appmodeldeploypoll`），分批发布记录由 `DeployStateGetter` 的分批分支取状态：

- 依赖资源检查与一次更新全部相同；之后不再看工作负载健康状态（分批期间工作负载长期处于部分更新），改为读取同名 GameDeployment 与 Rollout，按 4.5 计算批次状态，生成 `batchProgress`。只有 `releaseMode=canary` 的记录走该分支，`releaseMode=all` 的记录保持现有逻辑。
- 状态映射：`IsRolledBack` 为真时置为 `rolled-back`；批次状态为 `completed` 时置为 `deployed`；其余保持 `deploying`。主工作负载不存在置为 `failed`。终态后停止轮询。
- 进度通过 `UpdateBatchProgress` 写入，且先于状态落库，终态记录的进度停在终态时的值。进入终态时进度写入失败，本 tick 返回错误交给 asynq 重试；中间态写入失败只打日志。
- **分批发布记录不受轮询超时窗口限制**（`TaskPoller.DeployStatus.Timeout`）。永久暂停可以无限期等待人工确认，如果沿用超时窗口，记录会被置为 `polling-timeout`，`IsBatchReleasing()` 随之返回 false，冲突拦截失效，手动操作也会因"没有进行中的分批发布"被拒绝。
- 读取 Rollout 失败（含 CR 被删除）时不写进度，保留上一次的值，下个周期重试；连续失败沿用现有重试次数，耗尽后置为 `polling-broken`。
- 校验 Rollout 与主工作负载的部署 ID 注解（见 4.6），不属于本记录时按读取失败处理，不把其他发布的状态写进本记录。正常流程不会触发：部署同步更新工作负载、下发 Rollout 之后才投递轮询任务；再次部署后，旧记录的轮询读到新 Rollout 时，同一 tick 中的 `hasNewerDeploy` 先把旧记录置为 `canceled`，不计失败。

进度字段来源：

| 字段 | 来源 |
|------|------|
| `currentBatchIndex` / `rolloutPhase` / `pauseStartTime` | Rollout status，原样写入；批次序号大于等于批次总数（跳过剩余批次后、Kourse 处理前）时 `currentBatchIndex` 写为空，与 Kourse 处理后清空 `stepStatus` 一致 |
| `batchPhase` | `Status.BatchPhase(workload)` |
| `message` | 批次出错（`currentStepPhase=Error`）时取 `stepStatus.message`，否则取 `status.message` |
| `updatedReplicas` / `replicas` | GameDeployment `status.updatedReplicas` / `spec.replicas` |
| `workloadUpdateRevision` / `workloadCurrentRevision` | GameDeployment `status.updateRevision` / `status.currentRevision`；初始进度中为空 |
| `newImageTag` | 部署记录的镜像 |
| `oldImageTag` | 创建部署记录时写入初始进度：取该环境 / 泳道**最近一次 `deployed` 记录**的镜像（没有则为空）。不取最新记录：最新记录可能已回滚或失败，其镜像不是旧版本实例所用的镜像 |

创建分批部署记录时即写入初始进度（`pending`、总实例数、新旧镜像），首个轮询周期前查询接口也有值。

### 5.2 进度查询接口

`GET /apps/:appID/envs/:envName/batch-release?trafficLaneName=`，权限同"查看部署记录"，读该环境 / 泳道的最新部署记录：

- 最新记录是分批发布：返回策略快照（ID、名称、批次）、`batchProgress` 各字段，以及部署记录 ID 与状态（前端据此区分进行中 / 已部署 / 已回滚）。
- 没有部署记录，或最新记录是一次更新全部：`data` 为 `null`，不报错。

最新记录处于分批发布中（`IsBatchReleasing()`）时，进度和状态**实时读取集群**（`appmodel.GetLiveBatchReleaseState`，与轮询任务同一套计算）。手动操作和 Kourse 自身的推进（定时暂停到期、一批更新完成）都能立即看到，不用等轮询周期。约束：

- **只读不写**：部署记录仍只由轮询任务写入，避免两边写入互相覆盖；状态的终态流转、操作记录等仍由轮询任务完成。
- **校验归属**：要求 Rollout 与主工作负载的部署 ID 注解都等于该记录，否则（再次部署正在切换 Rollout 或尚未更新工作负载）读到的是上一次发布的状态，退回部署记录中的进度。
- **读取失败退回**：集群读取失败、Rollout 或主工作负载不存在时，退回部署记录中的进度，不报错。
- **状态可能先于部署记录**：实时读到发布完成或回滚完成时，`status` 已是 `deployed` / `rolled-back`，部署记录要等下一个轮询周期才更新。部署状态接口的 `inProgressReleaseMode`、冲突拦截仍以部署记录为准，最多再落后一个周期；前端判断分批发布状态时以本接口为准。
- 已结束的记录（`deployed` / `rolled-back` / `failed` 等）直接返回部署记录中的进度：Rollout 之后会被下一次部署替换或删除。

前端发现进行中的分批发布不依赖该接口：部署状态接口（`trpc-deploys/latest-status`、`taf-deploys/latest-status`）返回 `inProgressReleaseMode`（空表示没有进行中的渐进式发布，`canary` 表示分批发布进行中，以后可扩展 `blueGreen` 等），部署页轮询到为 `canary` 时再调用进度查询接口取批次详情。该字段在最新部署记录 `IsBatchReleasing()` 为真时取其发布方式，与 `hasDeployRecord` 一样不受接口返回构建记录还是部署记录影响：构建记录较新时 `status` / `releaseMode` 取自构建记录，不能用来判断。部署状态接口和部署记录列表还返回本条记录的 `releaseMode`（`all` / `canary`，存量记录为 `all`），列表另返回策略名称快照 `releaseStrategyName`。

### 5.3 冲突拦截

环境 / 泳道的最新部署记录处于分批发布中时，拒绝实例更新（灰度和全量）、删除实例、手动扩缩容，返回 `ErrBatchReleaseInProgress`（API 映射为 400 `INVALID_REQUEST`）。拦截只读库，不请求集群。

**新部署只限制批次**：分批发布进行中（包括 Rollout 卡在 `Running` 以外的状态）以及回滚后，也允许全量和分批部署。全量部署先删除 Rollout 再整批更新；分批部署只能沿用遗留 Rollout 的批次，保留 Rollout 直接更新工作负载，从第 0 批发布本次的版本，批次不同时返回 `ErrStrategyChangeNotAllowed`，见 4.2"上一次发布未结束时再次分批部署"。这个校验读集群中的 Rollout，不读部署记录：回滚后部署记录已是终态，但 Rollout 仍是 `RollbackCompleted`。进行中的部署记录由轮询任务发现有更新的部署后置为 `canceled`。

**下架不拦截**：下架先删除 Rollout 再删除工作负载，不会与控制器并发修改工作负载；而 Rollout 离开 `Running`（如回滚后 Pod 一直不就绪、`UpdatingPrimary` 卡住）时手动操作全部不可用，记录又不受轮询超时限制会一直停在 `deploying`，下架是平台内唯一的退路。

拦截放在 `Deployer` 的 `UpdateInstances`、`BatchDeleteInstances`、`Scale` 中，在读取最新部署记录后、任何集群操作之前以 `IsBatchReleasing` 判断。

重启实例、执行管理命令、调整北极星权重 / 隔离不经过上述方法，不受影响。

- 分批发布暂停期间构建完成的自动部署（`buildpoll` 调 `DeployByAppID`）同样会开始新的发布，终止进行中的分批发布。
- 新部署开始后，进行中的分批发布记录由轮询任务收尾：每个 tick 取状态之后、处理取状态的错误和写进度之前，判断同环境 / 泳道是否已有更新的部署记录，有则直接 `terminate` 为 `canceled`，丢弃本次取到的状态或错误，不写进度。否则：
  - 新部署是全量部署时，`Cleanup` 已删除 Rollout，旧记录取状态返回 `ErrRolloutNotFound` 走 `onFetchFailed`，失败额度耗尽后落 `polling-broken`，而不是 `canceled`。
  - 新部署再次分批时，Rollout 被重新 Apply，旧记录会写入新一轮的批次进度。

  一次判断同时覆盖取状态之前与取状态期间创建的新记录：`Deploy` 先创建部署记录再修改集群，取状态之后仍没有更新的记录，说明读到的状态不受新部署影响。代价是已有新部署时白取一次状态，随后记录即进入终态。

## 6. 已知风险与待办

- **`rolled-back` 状态的下游语义**：回滚后工作负载 spec 引用的仍是新镜像，但现有逻辑大多只认 `deployed`。已处理：
  - 镜像 tag 占用提示（usages 接口，只用于删除前提示，删除接口不拦截）：`rolled-back` 记录的镜像视为占用；分批发布记录处于回滚完成或进行中（含 `polling-broken`）时，回退检查最近一次 `deployed` 记录，未更新 / 已回退的实例所用的旧镜像同样视为占用。
  - 泳道部署前检查：基线泳道为 `rolled-back` 时工作负载仍在运行，视为已部署。
  - 轮询收尾：审计结果记为成功，extras 的 `status` 为 `rolled-back`；部署耗时指标的结果归为 `cancelled`（用户主动终止，不计入错误）。

  待处理：前端状态枚举；全量 / 灰度实例更新仍要求最新记录为 `deployed`，回滚后只能重新部署。
- **进度写入与其他写操作的竞争**：通用的 `UpdateRecord` 不写 `batchProgress`，进度由 `UpdateBatchProgress` 定向更新。轮询接入时必须走这个函数，不能把进度放进 `UpdateRecord` 的整记录写回。
- **webhook 缓存竞争**：4.2 的第 2、4 步是对 webhook 缓存未同步的兜底，需要在真实集群验证。
- **轮询中断**：记录置为 `polling-broken` 后不再是"分批发布中"，但集群中的 Rollout 可能仍在进行，兜底方式另行设计。
