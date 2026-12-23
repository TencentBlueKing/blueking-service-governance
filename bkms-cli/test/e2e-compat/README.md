# bkms-cli 历史版本兼容性 E2E 测试

用于验证**历史版本 bkms-cli ↔ 当前 bkms-server（测试环境 API）**的兼容性：每个历史版本都完整执行
该版本支持的全部可执行叶子命令（含继承自更早版本的命令），逐条真实调用测试环境 API 并断言结果，
避免服务端改动破坏仍在使用旧版 CLI 的用户工作流。

## 目录

- `manifests/v<版本>.txt` — **增量**命令清单：`v1.0.1.txt` 为基线全量，之后每个文件只记录该版本新增的命令。
  运行时按版本号升序累积去重，得到被测版本的完整清单（如 1.0.3 = 1.0.1 + 1.0.2 + 1.0.3）。
- `e2e_test.go` — Ginkgo 套件入口、`BeforeSuite`（覆盖度校验、登录、共享临时 App）、`commandIt`
- `env_test.go` — 环境变量读取、隔离 CLI 配置文件生成
- `manifest_test.go` — 版本解析、增量清单累积
- `suite_test.go` — `compatSuite`：CLI 执行与严格断言辅助（`mustOK` / `expectAPIError` / `expectJSON*` 等）
- `resources_test.go` — 临时资源（App / 环境 / envvar key / 短名称）的创建、命名与清理，各类 spec 模板
- `scenarios_*_test.go` — 按命令域划分的场景：`app`、`appspec`（含 app-cfg-file）、`env`、`envvar`、`misc`（config / auth / version / update / workspace）
- `testdata/` — appspec 等 YAML fixture
- `download-cli.sh` — 下载并 sha256 校验指定版本 Release 产物（仅 linux/amd64）

## 运行

```bash
# 指定版本（首次自动下载 GitHub Release 产物）；默认 4 个 ginkgo 进程并行
make e2e-compat-test CLI_VERSION=1.0.7

# 调整并发度 / 串行执行
make e2e-compat-test CLI_VERSION=1.0.7 COMPAT_PROCS=1

# 使用已下载好的二进制（跳过下载）
BKMS_CLI_BIN=/path/to/1.0.1/bkms-cli make e2e-compat-test CLI_VERSION=1.0.1
```

需准备 `test/e2e-compat/.env`（已 gitignore）：

```bash
export BKMS_USERNAME=...
export BKMS_TOKEN=...
export BKMS_API_URL=https://your-bkms-api.example.com
export BKMS_WORKSPACE_ID=<workspace-id>
export BKMS_APP_ID=<app-id>
export BKMS_ENV_NAME=<env-name>
# 可选：创建临时环境时使用的集群 ID；未设置时自动从被测环境的 cluster 字段解析
# export BKMS_CLUSTER_ID=...
```

## 断言原则

本套件用于**检验当前 bkms-server API 对历史版本 CLI 是否仍然兼容**，不是让测试尽量通过：

- 正向命令一律用 `mustOK` 断言成功，并校验输出结构或业务字段（JSON 用 `expectJSON*`，而非匹配 `[` / `null` / `{}` 等宽泛子串）；
- 负向命令用 `expectAPIError(status, substr, ...)` 精确断言服务端 HTTP 状态码与错误文案；未知 5xx、认证失败、本地参数解析失败（`unknown flag` 等）都会判失败；
- 已知历史版本与当前服务端不兼容的接口（例如旧版 `app deploy precheck` / `app publish history` 使用已移除的路径）**不做宽容接受**，直接暴露为失败；
- 测试环境缺少前置条件时（如空间 `BkMonitorProjectID` 为空导致监控接口返回明确的前置条件错误、空间下没有可引用的组件实例、环境未加入 port-forward 白名单），使用显式 `Skip` 并输出原因，不计为通过；
- 其余前置条件通过真实操作准备（如先 `app deploy create` 建立部署记录、先开启 dev-mode），而不是接受任意错误。

## 并发模型

**版本之间按版本号从小到大串行（流水线循环），同一版本内全部场景可并行**。依据如下：

| 共享对象 | 涉及场景 | 为何可并行 |
|---|---|---|
| CLI 配置文件 | `login` / `logout` / `workspace set/unset` / `config set` | 1.0.1~1.0.8 中只有这 5 个命令会写配置（`config.G.Dump` / `SetEndpoints`），场景内均使用独立 scratch 配置；其余命令只读 |
| 临时 App | 绝大多数写场景 | 每个场景 `createTempApp` 独享，名称含进程随机后缀 + 原子序号 |
| 部署 | `app deploy *` | 服务端部署锁 key 为 `appID:env:lane`（`pkg/deploy/helm/lock.go`），各场景 appID 不同 |
| dashboard 绑定 | `app dashboard *` | 唯一索引 `appID + uid`（`pkg/observability/bkmonitor/dashboard/store.go`），各场景 App 不同 |
| polaris 配置 | `app polaris *` | 唯一索引 `appID + name`（`pkg/extension/addon/polaris/store.go`），`createNewService: false` 不创建外部服务 |
| 组件引用计数 | `app component *` | `$push` + `$inc` 原子更新（`appmodel/store.go`、`component/instance_count.go`） |
| workspace / env 级环境变量 | `envvar * scoped/env` | 按 `workspace + scope + key` upsert（`envvars/store.go`），key 含唯一后缀 |
| 共享 App 的应用级环境变量 | `envvar * app` | 按 key 原子 `$push` / `$set` / `$pull`（`appmodel/store.go`），key 含唯一后缀 |
| `BKMS_APP_ID` 镜像快照 | `app image list/refresh/promote` | 刷新由 `TrySetRefreshing` 互斥、只 upsert 不删除快照（`image/snapshot/service.go`），场景接受 "already being refreshed" |
| `BKMS_APP_ID` / `BKMS_ENV_NAME` 只读或明确失败型请求 | `app build/deploy/instance list`、`precheck`、`instance *`（共享 App 的 admin 命令与伪实例） | 不修改服务端状态 |

必须串行的只有：

- **不同版本之间**：流水线将 `VERSIONS` 按语义版本升序（`sort -u -V`）排序后逐个执行，前一版本结束才开始下一版本，禁止并行；
- **单个场景内部**：创建 → 操作 → 删除的步骤顺序；
- **每个 ginkgo 进程的 `BeforeSuite`**：登录、写隔离配置、创建该进程的共享临时 App，先于本进程所有场景。
