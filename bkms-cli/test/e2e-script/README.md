# bkms-cli E2E 测试

基于 [testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript)：
用 txtar 脚本驱动编译后的 CLI 二进制，做黑盒断言。

## 运行

```bash
# 全量
make e2e-script-test
# 单领域
go test -run TestApp ./test/e2e-script/
# 单脚本
go test -run 'TestApp/crud' ./test/e2e-script/
```

需先准备 `test/e2e-script/.env`（已 gitignore），含 `BKMS_API_URL`、`BKMS_USERNAME`、
`BKMS_TOKEN`、`BKMS_WORKSPACE_ID`、`BKMS_APP_ID`、`BKMS_ENV_NAME`；可选 `BKMS_ROLLOUT_STRATEGY`
（工作空间内已存在的 rollout 策略 ID 或名称，未设置时跳过依赖它的用例）。
`make` 会自动加载；直接用 `go test` 需自行导出并设置 `BKMS_CLI_BIN`。

## 目录

脚本按领域分目录，每个目录一个测试函数：`app/` → `TestApp`、`appspec/` → `TestAppspec`、
`base/` → `TestBase`、`deploy/`、`envvar/`、`extension/`、`rollout/`（分批发布与 rollout 策略，只读查询和提交前
即失败的场景，不会真正发起 rollout）、`unauth/`（未认证场景，配置不含 token）。

Go 侧：`e2e_test.go`（入口）、`setup.go`（环境变量注入 + 登录，底层复用 `test/internal/e2eutil`）、`cmds.go`（自定义命令，通用的 JSON 断言与 `logintoken` 来自 `test/internal/e2eutil/cmds.go`，与 e2e-compat 共用）。

新增脚本：直接在领域目录下建 `.txtar`。新增领域：`Params.Dir` 不递归，需在
`e2e_test.go` 加一行 `func TestFoo(t *testing.T) { runDomain(t, "foo", setup) }`。

## 脚本变量

Setup 注入（testscript 默认只传 `PATH`）：

- `$BKMS_CLI_BIN` — CLI 路径，所有 `exec` 用它
- `$BKMS_CLI_CONFIG` — 隔离的配置文件，不污染 `~/.bkms`
- `$BKMS_*` — `.env` 各项原样透传，`BKMS_TOKEN` 除外（失败日志会打印全部脚本变量），需要时用 `logintoken`
- `$UNIQUE` — 每脚本独享时间戳，用于无冲突资源名
- `$APP_SPEC` — 含唯一 app 名的 spec 文件路径

## 自定义条件

- `[env:NAME]` — 环境变量 `NAME` 非空时执行该行，用于按可选配置跳过用例

## 自定义命令

其余用 testscript 内置命令：

- `jsonhas <path>...` — stdout 是 JSON 且含指定字段，支持 `!`
- `jsonfield <path>=<value>` — 字段值（按 `%v` 格式化）匹配，支持 `!`；值含空格时整个参数加单引号
- `jsonarray` — stdout 是 JSON 数组或 `null`（空列表的两种合法表示）
- `outputequal <cli args...>` — 分别以 `-o yaml`、`-o json` 执行同一条命令，断言两者语义等价；
  有输出的非零退出（如 precheck 未通过）照常比较；执行后 stdout 为 JSON，可继续接 `jsonhas` / `jsonfield`
- `logintoken` — 用 `BKMS_TOKEN` 执行 `login --access-token`，token 不进入脚本变量，支持 `!`

`<path>` 为点分路径：对象按键、数组按下标，如 `preStop.exec.shCommand`、`0.name`。
回读断言优先校验嵌套字段（如 `liveness.probeHandler.type=HTTP`），只校验顶层或 `stdout .`
无法发现字段名与服务端不一致导致的静默丢数据。

注意：本版本 testscript 不支持 `?` 前缀（允许失败），需要容忍失败时用 `outputequal` 或 `! exec`。

错误断言用内置 `stderr <regex>`，成功输出用 `stdout <regex>`（两者均为 RE2 正则，
`(?m)` 多行匹配）。CLI 错误统一走 stderr，正常输出走 stdout。
