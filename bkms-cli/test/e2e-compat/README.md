# bkms-cli 历史版本兼容性 E2E 测试

用于验证**历史版本 bkms-cli ↔ 当前 bkms-server（测试环境 API）**的兼容性：
固定每个历史版本的完整命令清单（`manifests/v<版本>.txt`），对清单中的**每一条可执行叶子命令**
逐条真实调用测试环境 API 并断言结果，避免服务端改动破坏仍在使用旧版 CLI 的用户工作流。

## 目录

- `manifests/v1.0.1.txt` ~ `v1.0.7.txt` — 从各版本 GitHub Release 二进制递归解析 `--help` 冻结的可执行叶子命令清单
- `e2e_test.go` — 入口 `TestCompat`：校验覆盖度（清单内每条命令必须有场景），按清单顺序串行执行
- `harness_test.go` — 环境变量读取、隔离配置文件、CLI 执行辅助、临时 App 创建/清理
- `scenarios_test.go` — 每个命令的兼容性场景（按版本做必要适配）
- `testdata/` — appspec 等 YAML fixture
- `download-cli.sh` —— 下载并校验指定版本 Release 产物（仅 linux/amd64）

## 运行

```bash
# 指定版本（首次会自动下载 GitHub Release 产物并校验 sha256）
make e2e-compat-test CLI_VERSION=1.0.7

# 使用已下载好的二进制（跳过下载）
BKMS_CLI_BIN=/path/to/1.0.1/bkms-cli make e2e-compat-test CLI_VERSION=1.0.1
```

需准备 `test/e2e-compat/.env`（已 gitignore），内容与 `test/e2e-script/.env` 一致：

```bash
export BKMS_USERNAME=...
export BKMS_TOKEN=...
export BKMS_API_URL=https://stag.bkms.woa.com
export BKMS_WORKSPACE_ID=bkmsstage
export BKMS_APP_ID=huiwen-cli-test-i17qvt
export BKMS_ENV_NAME=huiwen
```

`make` 会自动加载该文件；直接用 `go test` 时需自行导出，并额外设置 `BKMS_CLI_VERSION`
与 `BKMS_CLI_BIN`：

```bash
BKMS_CLI_VERSION=1.0.7 BKMS_CLI_BIN=/tmp/release/1.0.7/bkms-cli go test -v -timeout 120m ./test/e2e-compat/
```

## 设计要点

- **严格串行**：所有场景共享真实测试环境资源，不使用 `t.Parallel()`，多版本通过流水线多 stage 串行执行。
- **资源隔离与清理**：每个场景使用唯一前缀（`compat-<时间戳>-<序号>`）创建临时 App / 环境 /
  envvar / polaris 配置 / dashboard 绑定等，并通过 `t.Cleanup` 删除；不会修改 `BKMS_APP_ID`
  的配置（只读查询与个别只读类写操作如 `app image refresh` 除外）。
- **按版本适配**：
  - App 创建 spec：1.0.1~1.0.6 使用 `type: trpc` + `appModelSpec.trpcSpec`，1.0.7 起使用
    `framework`/`language`/`frameworkConfigFile`；
  - 1.0.3 起新增 `app dashboard *`、`app env *`、`workspace dashboard list`；
  - 1.0.4 起 `app publish` 变为父命令并新增 `app publish history`，`app app-cfg-file *` 移除 `--name`；
  - 1.0.6 起新增 `app publish restart`，`deploy *`/`publish history` 支持 `--env-type`；
  - 1.0.7 起新增 `app image promote`/`app image refresh`。
- **服务端状态相关的命令**：如 `app publish`（未开启 dev-mode 返回 400）、`app build create`
  （imageRegistry 不支持 bkci 构建返回 500）、`app deploy precheck`（1.0.1~1.0.2 对应接口已下线返回 404）
  等，通过 `acceptAPIError` 断言命令**确实到达服务端并收到服务端业务响应**（而非本地参数/未知命令错误）。
- **`update --check`**：仅查询更新源不安装；网络异常时记录日志不失败，但未知参数会失败。

## 新增版本 / 更新清单

对每个新历史版本（历史版本号不再变化，清单通常无需更新）：

1. 下载该版本二进制并生成命令清单：

```bash
sh ./test/e2e-compat/download-cli.sh 1.0.8
python3 - <<'PY'
# 递归解析 --help 输出中 "Available Commands" 即可执行叶子命令，每行一条
PY
```

2. 若清单出现新命令，在 `scenarios_test.go` 中补充场景，否则忽略该版本时会因覆盖度校验失败而报错。
