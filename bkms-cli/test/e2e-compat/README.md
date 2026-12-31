# bkms-cli 历史版本矩阵测试

用 GitHub Release 的历史版本 CLI（linux/amd64，v1.0.1 ~ v1.0.7）真实调用当前 bkms-server，检验服务端 API 对旧版 CLI 的兼容性。与 `test/e2e-script` 的区别见 [bkms-cli README](../../README.md#e2e-测试)。

> **测试原则**：本测试的目标是发现 API 兼容性问题，而不是去拟合用例通过。
> 用例失败时先定位根因（服务端 API 变更、历史 CLI 缺陷或测试自身错误），仅在测试自身设计有误时修改用例，不得为通过而放宽断言。

## 运行

```bash
# 单个版本（自动下载 Release 产物并 sha256 校验）
make e2e-compat-test CLI_VERSION=1.0.7

# 串行执行 / 使用本地二进制
make e2e-compat-test CLI_VERSION=1.0.7 COMPAT_PROCS=1
BKMS_CLI_BIN=/path/to/bkms-cli make e2e-compat-test CLI_VERSION=1.0.1
```

环境变量写在 `test/e2e-compat/.env`（已 gitignore）：

```bash
export BKMS_USERNAME=...
export BKMS_TOKEN=...
export BKMS_API_URL=https://your-bkms-api.example.com
export BKMS_WORKSPACE_ID=<workspace-id>
export BKMS_APP_ID=<app-id>
export BKMS_ENV_NAME=<env-name>
# 可选：创建临时环境用的集群 ID，未设置时从被测环境解析
# export BKMS_CLUSTER_ID=...
# 可选：被测 App 实例实际监听的端口，默认 80
# export BKMS_PF_REMOTE_PORT=...
```

## 设计

- **命令清单**：`manifests/v<版本>.txt` 只记录该版本相对上一版本的变化：普通行为新增命令，`-<命令>` 为从该版本起删除的命令。运行时按版本升序累积，每个版本都跑完整清单（如 1.0.3 = 1.0.1 + 1.0.2 + 1.0.3）。清单中的每个命令必须恰好有一个场景脚本，缺失或重复时直接失败；清单之外的脚本（后续版本才有的命令）不执行。
- **执行顺序**：多个版本必须按版本号从小到大逐个串行；同一版本内的场景并行执行（`COMPAT_PROCS`，默认 4）。
- **场景形式**：每个命令一个 testscript（txtar）脚本，入口为 `TestCompat`（`go test`），与 e2e-script 使用同一测试框架，但脚本各自维护。
- **版本差异**：同一命令在不同版本间的参数、输出位置或输出字段不同时，在脚本内用 `[version:>=X.Y.Z]` 分支断言，每个分支都精确匹配该版本的真实行为，不用「或」放宽。
- **资源隔离**：写操作使用每个场景独享的临时 App、带唯一后缀的 envvar key / 环境名；每个脚本使用独立的 CLI 配置文件，login / logout / workspace set 等不会互相影响。临时资源在脚本结束时清理。

## 维护

发布新版本 `vX.Y.Z` 后：

1. 新增 `manifests/vX.Y.Z.txt`，写入新增的命令；删除的命令写成 `-<命令>`（如 `-app foo`），该命令从此版本起不再测试，更早的版本仍会测试。命令没有变化时也要建文件（只写注释即可），否则该版本无法运行。
2. 为新增命令编写 txtar 场景 `scripts/<命令域>/<命令>.txtar`，文件名为命令名、空格换成下划线（如 `env_create.txtar`）。同一命令在不同版本间参数或输出不同时，用 `[version:>=X.Y.Z]` 条件区分。
3. 把新版本加入流水线的 `VERSIONS`，并更新 `Makefile` 中 `CLI_VERSION` 的默认值。
4. 跑完后，把新发现的问题更新到下方「兼容性现状」。

下线某个历史版本时，只需从流水线的 `VERSIONS` 中移除，清单文件要保留，因为后续版本的清单在它的基础上累积。

清单解析有单元测试：`go test ./test/e2e-compat/internal/...`（也包含在 `make test` 中）。

## 编写场景

脚本写法与 [e2e-script](../e2e-script/README.md) 相同（`exec` / `stdout` / `jsonhas` 等），以下是本套件额外提供的内容。

注入的变量：

- `$BKMS_CLI_BIN`：被测版本 CLI；`$BKMS_CLI_VERSION`：被测版本号
- `$BKMS_CLI_CONFIG`：每个脚本独享的已认证配置
- `$BKMS_API_URL`、`$BKMS_WORKSPACE_ID`、`$BKMS_APP_ID`、`$BKMS_ENV_NAME`、`$BKMS_PF_REMOTE_PORT`：同 `.env`（不注入 token）
- `$SHARED_APP`：本次运行创建的共享临时 App，供只读场景使用，运行结束后删除
- `$TESTDATA`：`testdata/` 的绝对路径，引用共用 fixture
- `$UNIQUE` / `$SUFFIX`：本次运行的唯一标识与每个脚本唯一的短后缀，用于生成临时资源名
- `$ENVVAR_KEY`：每个脚本唯一的 envvar key

自定义命令：

| 命令 | 说明 |
|---|---|
| `tempapp <VAR> <前缀>` | 按被测版本的 spec 格式创建临时 App，ID 写入 `$VAR`，脚本结束时删除 |
| `appspec <file> <name>` | 生成被测版本格式的 App 创建 spec（1.0.7 起用 `framework`，之前用 `type: trpc`） |
| `cleanup <cli 参数...>` | 注册脚本结束时执行的 CLI 命令，用于删除临时资源；资源创建成功后立即注册 |
| `fact <VAR> <名称>` | 读取测试环境事实：`cluster-id`、`dashboard-uid`、`component-name`、`running-instance` |
| `apierror <状态码> <文案...>` | 断言上一条命令失败于服务端：输出包含 `[状态码]` 与全部文案，本地参数错误（`unknown flag` 等）判失败 |
| `execallow <cmd> <args...>` | 执行命令但不以退出码判定成败，由后续断言检查输出（如 precheck 未通过时退出码为 1） |
| `capture <VAR> <regexp>` | 从上一条命令的 stdout 提取正则第一个分组写入 `$VAR` |
| `expand <src> <dst>` | 展开文件中的 `$VAR`，变量为空时失败；用于 txtar 内的 spec 模板 |
| `portforward <instance>` | 建立 port-forward 并经本地端口发起一次连接，隧道建立失败则失败 |
| `jsonhas` / `jsonfield` / `jsonarray` / `logintoken` | 与 e2e-script 共用，定义在 `../internal/e2eutil/cmds.go` |

条件：

- `[version:>=X.Y.Z]`：被测版本不低于 X.Y.Z，取反写 `[!version:>=X.Y.Z]`
- `[monitor-ready]`、`[has-dashboard]`、`[has-component]`、`[has-running-instance]`：测试环境前置条件，仅用于 `skip`；查询本身出现非预期错误时脚本失败，不会被当作「不满足」

各版本的已知行为差异（编写断言时注意）：

- 1.0.3 之前错误信息输出到 stdout，1.0.3 起输出到 stderr；`apierror` 同时检查两者，需要断言「没有出现某错误」时 `stdout` 与 `stderr` 都要取反检查。
- `app deploy precheck` 的 JSON 字段随版本增加，见 `scripts/app/app_deploy_precheck.txtar`。
- `app create` 的 spec 格式在 1.0.7 变化，统一用 `appspec` / `tempapp` 生成。

## 断言原则

以上述测试原则为准：

- 成功路径：断言命令成功，并校验 JSON 结构或写入后回读的业务字段。
- 失败路径：用 `apierror` 精确断言状态码与错误文案；未知 5xx、本地参数错误一律判失败。
- 已知的兼容性问题不做宽容处理，保持失败。
- 只有测试环境缺少前置条件（监控项目未配置、空间下没有可引用的组件、被测环境无 Running 实例）时才用条件 `skip` 并写明原因；其余前置条件通过真实操作准备（如先部署、先开启 dev-mode）。

## 兼容性现状

已发现的问题（暂未处理）：

| 命令 | 受影响版本 | 原因 | 归属 |
|---|---|---|---|
| `app deploy precheck` | 1.0.1 ~ 1.0.2 | 调用的 `trpc-deploys/env-var-precheck` 已被服务端移除，返回 404 | 服务端 API 变更 |
| `app publish history` | 1.0.4 ~ 1.0.5 | 调用的 `GET /devmode/{app}/envs/{env}/publish-records` 已迁移为 `GET /devmode/{app}/publish-records`，返回 404 | 服务端 API 变更 |
| `app appspec labels/annotations edit`（默认级） | 1.0.1 ~ 1.0.4 | 请求体多包了一层 `appSpecLabels` / `appSpecAnnotations`，服务端忽略未知字段并返回 200，配置被静默写空 | 历史 CLI 缺陷 |
| `app appspec lifecycle view` | 1.0.1 ~ 1.0.7 | CLI 按 `_type` 解析，服务端返回的是 `type`，导致 `preStop` / `postStart` 不显示 | 历史 CLI 缺陷 |

服务端支持的最低 CLI 版本：

| 维度 | 标准 | 最低版本 |
|---|---|---|
| API 可用 | 所有命令的接口存在且请求被接受 | 1.0.6（1.0.3 也满足，但 1.0.4 ~ 1.0.5 不满足） |
| 数据正确 | 写入与读回一致，没有静默丢数据 | 1.0.6 |
| CLI 功能完整 | 包括展示在内的端到端功能都正确 | 1.0.8（根据代码推断，未纳入矩阵实测） |

说明：

- 1.0.3 ~ 1.0.6 的 precheck 依赖服务端已标记废弃的 `trpc-deploys/precheck` / `taf-deploys/precheck`，这两个路由移除后，前两项的最低版本会变为 1.0.7。
- dashboard 相关命令因测试空间未配置监控项目被 Skip，不在上述结论内。

## 目录

- `compat_test.go`：入口 `TestCompat`、按清单选取脚本、登录、共享 App、注入变量
- `cmds_test.go`：自定义命令与 `version` 条件
- `facts_test.go`：测试环境事实与前置条件
- `env_test.go` / `manifest_test.go`：环境变量加载、被测版本识别与清单加载
- `scripts/<命令域>/<命令>.txtar`：场景脚本
- `internal/manifest/`：版本号解析与清单累积（含单元测试）
- `../internal/e2eutil/`：与 e2e-script 共用的环境变量加载、隔离配置、登录与 JSON 断言命令
- `manifests/`、`testdata/`：命令清单、YAML fixture
- `download-cli.sh`：下载并校验 Release 产物
