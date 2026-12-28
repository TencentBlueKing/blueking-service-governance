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

- **命令清单**：`manifests/v<版本>.txt` 只记录该版本相对上一版本的变化：普通行为新增命令，`-<命令>` 为从该版本起删除的命令。运行时按版本升序累积，每个版本都跑完整清单（如 1.0.3 = 1.0.1 + 1.0.2 + 1.0.3）。清单中的命令没有对应场景时，`BeforeSuite` 直接失败。
- **执行顺序**：多个版本必须按版本号从小到大逐个串行；同一版本内的场景由 ginkgo 多进程并行（`COMPAT_PROCS`，默认 4）。
- **资源隔离**：写操作使用每个场景独享的临时 App、带唯一后缀的 envvar key / 环境名，会改配置的命令（login / logout / workspace set 等）使用独立配置文件，场景结束后清理。

## 维护

发布新版本 `vX.Y.Z` 后：

1. 新增 `manifests/vX.Y.Z.txt`，写入新增的命令；删除的命令写成 `-<命令>`（如 `-app foo`），该命令从此版本起不再测试，更早的版本仍会测试。命令没有变化时也要建文件（只写注释即可），否则该版本无法运行。
2. 为新增命令在对应的 `scenarios_*_test.go` 中用 `commandIt("<命令>", ...)` 编写场景。同一命令在不同版本间参数或输出不同时，用 `s.ver.AtLeast(...)` 区分。
3. 把新版本加入流水线的 `VERSIONS`，并更新 `Makefile` 中 `CLI_VERSION` 的默认值。
4. 跑完后，把新发现的问题更新到下方「兼容性现状」。

下线某个历史版本时，只需从流水线的 `VERSIONS` 中移除，清单文件要保留，因为后续版本的清单在它的基础上累积。

清单解析有单元测试：`go test ./test/e2e-compat/internal/...`（也包含在 `make test` 中）。

## 断言原则

以上述测试原则为准：

- 成功路径：用 `mustOK` 断言命令成功，并校验 JSON 结构或写入后回读的业务字段。
- 失败路径：用 `expectAPIError(status, msg)` 精确断言状态码与错误文案；未知 5xx、本地参数错误（`unknown flag` 等）一律判失败。
- 已知的兼容性问题不做宽容处理，保持失败。
- 只有测试环境缺少前置条件（监控项目未配置、空间下没有可引用的组件、被测环境无 Running 实例）时才显式 `Skip` 并输出原因；其余前置条件通过真实操作准备（如先部署、先开启 dev-mode）。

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

- `e2e_test.go`：套件入口、`BeforeSuite` / `AfterSuite`、`commandIt`
- `suite_test.go`：CLI 执行与断言辅助
- `resources_test.go`：临时资源的创建、清理与 spec 模板
- `scenarios_*_test.go`：按命令域划分的场景
- `env_test.go` / `manifest_test.go`：环境变量加载、被测版本识别与清单加载
- `internal/manifest/`：版本号解析与清单累积（含单元测试）
- `../internal/e2eutil/`：与 e2e-script 共用的环境变量加载、隔离配置与登录
- `manifests/`、`testdata/`：命令清单、YAML fixture
- `download-cli.sh`：下载并校验 Release 产物
