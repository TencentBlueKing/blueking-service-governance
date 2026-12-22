# bkms-cli 历史版本兼容性 E2E 测试

用于验证**历史版本 bkms-cli ↔ 当前 bkms-server（测试环境 API）**的兼容性：
固定每个历史版本的完整命令清单（`manifests/v<版本>.txt`），每个版本都完整执行该版本清单中的
全部命令（含继承自历史版本的所有命令），逐条真实调用测试环境 API 并断言结果，
避免服务端改动破坏仍在使用旧版 CLI 的用户工作流。

## 目录

- `manifests/v1.0.1.txt` ~ `v1.0.7.txt` — 从各版本 GitHub Release 二进制递归解析 `--help` 冻结的完整可执行叶子命令清单
- `e2e_test.go` — Ginkgo 套件入口 `TestCompat`：校验覆盖度（清单内每条命令必须有场景），按清单顺序串行执行
- `harness_test.go` — 环境变量读取、冻结清单加载、隔离配置文件、CLI 执行辅助、临时 App 创建/清理
- `scenarios_test.go` — Ginkgo `Describe`/`commandIt` 组织的每个命令的兼容性场景（按版本做必要适配）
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
export BKMS_API_URL=https://your-bkms-api.example.com
export BKMS_WORKSPACE_ID=<workspace-id>
export BKMS_APP_ID=<app-id>
export BKMS_ENV_NAME=<env-name>
# 可选：创建临时环境时使用的集群 ID；未设置时自动从被测环境的 cluster 字段解析
# export BKMS_CLUSTER_ID=...
```

`make` 会自动加载该文件；直接用 `go test` 时需自行导出，并额外设置 `BKMS_CLI_VERSION`
与 `BKMS_CLI_BIN`：

```bash
BKMS_CLI_VERSION=1.0.7 BKMS_CLI_BIN=/tmp/release/1.0.7/bkms-cli go test -v -timeout 120m ./test/e2e-compat/
```
