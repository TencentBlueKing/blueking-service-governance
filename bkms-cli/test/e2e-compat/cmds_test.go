/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package e2ecompat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/e2e-compat/internal/manifest"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

const (
	// cliTimeout 单条辅助 CLI 命令（创建、清理临时资源等）的超时时间。
	cliTimeout = 2 * time.Minute
	// versionCondPrefix 版本条件前缀，如 [version:>=1.0.7]。
	versionCondPrefix = "version:>="
)

// localFailureMarkers CLI 本地参数解析失败的特征，出现即说明请求没有发到服务端。
var localFailureMarkers = []string{
	"unknown command",
	"unknown flag",
	"unknown shorthand flag",
	"required flag(s)",
	"accepts ",
	"requires at least",
	"invalid argument",
	"flag needs an argument",
}

// appIDRe 匹配 `app create` 输出中的 "  ID:   <id>"，各历史版本格式一致。
var appIDRe = regexp.MustCompile(`(?m)^\s*ID:\s+(\S+)\s*$`)

// syncBuffer 并发安全的输出缓冲。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// cmds 返回本套件的自定义命令（含 e2eutil 共用命令）。
func (r *runner) cmds() map[string]func(ts *testscript.TestScript, neg bool, args []string) {
	cmds := e2eutil.Cmds()
	cmds["tempapp"] = r.cmdTempApp
	cmds["appspec"] = r.cmdAppSpec
	cmds["cleanup"] = r.cmdCleanup
	cmds["fact"] = r.cmdFact
	cmds["portforward"] = r.cmdPortForward
	cmds["apierror"] = cmdAPIError
	cmds["execallow"] = cmdExecAllow
	cmds["capture"] = cmdCapture
	cmds["expand"] = cmdExpand
	return cmds
}

// condition 支持 [version:>=X.Y.Z] 与测试环境前置条件（见 facts）。
func (r *runner) condition(cond string) (bool, error) {
	if raw, ok := strings.CutPrefix(cond, versionCondPrefix); ok {
		want, err := manifest.ParseVersion(raw)
		if err != nil {
			return false, err
		}
		return r.ctx.ver.AtLeast(want.Major, want.Minor, want.Patch), nil
	}
	return r.facts.condition(cond)
}

// appSpec 返回被测版本可识别的 App 创建 spec：1.0.7 起用 framework 字段，之前用 type: trpc + trpcSpec。
func (r *runner) appSpec(name string) string {
	if r.ctx.ver.AtLeast(1, 0, 7) {
		return fmt.Sprintf(`name: %s
framework: trpc
language: go
buildConfig:
  sourceType: imageRegistry
  imageBuildConfig:
    name: mirrors.example.com/test/e2e-image
appModelSpec:
  command: ["/usr/local/trpc/bin/server"]
frameworkConfigFile:
  name: trpc_go.yaml
  mountDir: /usr/local/trpc/conf
`, name)
	}
	return fmt.Sprintf(`name: %s
type: trpc
buildConfig:
  sourceType: imageRegistry
  imageBuildConfig:
    name: mirrors.example.com/test/e2e-image
appModelSpec:
  trpcSpec:
    language: go
    fileName: trpc_go.yaml
    filePath: /usr/local/trpc/conf
`, name)
}

// createApp 用被测版本创建临时 App，返回服务端生成的 ID。
func (r *runner) createApp(prefix string) (string, error) {
	name := fmt.Sprintf("%s-%s-%d", prefix, r.unique, r.seq.Add(1))
	f, err := os.CreateTemp("", name+"-*.yaml")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(r.appSpec(name)); err != nil {
		_ = f.Close()
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	out, combined, err := r.cli("app", "create", "-f", f.Name())
	if err != nil {
		return "", fmt.Errorf("bkms-cli app create: %w\n%s", err, combined)
	}
	m := appIDRe.FindStringSubmatch(out)
	if len(m) != 2 {
		return "", fmt.Errorf("cannot parse app ID from output:\n%s", combined)
	}
	return m[1], nil
}

// deleteApp 删除临时 App；存在部署时 app delete 会被拒绝，先删部署。
func (r *runner) deleteApp(id string) error {
	_, _, _ = r.cli("app", "deploy", "delete", "--app", id, "--env", r.ctx.cfg.EnvName, "--yes")
	if _, combined, err := r.cli("app", "delete", "--app", id, "--yes"); err != nil {
		return fmt.Errorf("delete app %s: %w\n%s", id, err, combined)
	}
	return nil
}

// cli 用基础配置执行被测版本 CLI，返回 stdout 与合并输出。
func (r *runner) cli(args ...string) (stdout, combined string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.ctx.cfg.Bin, args...) //nolint:gosec // 固定执行被测二进制
	cmd.Env = e2eutil.CommandEnv(r.cfgPath)
	var out bytes.Buffer
	all := &syncBuffer{}
	cmd.Stdout = io.MultiWriter(&out, all)
	cmd.Stderr = all
	err = cmd.Run()
	return out.String(), all.String(), err
}

// cmdTempApp 创建脚本独享的临时 App，ID 写入变量，脚本结束时删除：tempapp <VAR> <name-prefix>
func (r *runner) cmdTempApp(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: tempapp <VAR> <name-prefix>")
	}
	id, err := r.createApp(args[1])
	if err != nil {
		ts.Fatalf("tempapp: %v", err)
	}
	ts.Setenv(args[0], id)
	ts.Defer(func() {
		if delErr := r.deleteApp(id); delErr != nil {
			ts.Logf("tempapp cleanup: %v", delErr)
		}
	})
}

// cmdAppSpec 写入被测版本可识别的 App 创建 spec：appspec <file> <name>
func (r *runner) cmdAppSpec(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: appspec <file> <name>")
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[0]), []byte(r.appSpec(args[1])), 0o600))
}

// cmdCleanup 注册脚本结束时执行的 CLI 命令（如删除临时资源），失败只记录：cleanup <cli args...>
func (r *runner) cmdCleanup(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) == 0 {
		ts.Fatalf("usage: cleanup <cli args...>")
	}
	ts.Defer(func() {
		if _, combined, err := r.cli(args...); err != nil {
			ts.Logf("cleanup bkms-cli %s failed: %v\n%s", strings.Join(args, " "), err, combined)
		}
	})
}

// cmdFact 把测试环境中的已有资源写入变量：fact <VAR> <name>
// 使用前需用对应条件（如 [!has-dashboard] skip）跳过资源不存在的情况。
func (r *runner) cmdFact(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: fact <VAR> <%s>", strings.Join(factNames, "|"))
	}
	val, err := r.facts.value(args[1])
	if err != nil {
		ts.Fatalf("fact %s: %v", args[1], err)
	}
	ts.Setenv(args[0], val)
}

// cmdPortForward 后台启动 port-forward 并向本地端口发起连接，断言隧道建立成功：portforward <instance>
// 只有本地有连接进来，CLI 才会建立隧道，从而覆盖服务端的白名单校验、Pod 连接与 WebSocket 升级。
func (r *runner) cmdPortForward(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: portforward <instance>")
	}
	port, err := freeLocalPort()
	ts.Check(err)

	out := &syncBuffer{}
	cmd := exec.Command(ts.Getenv("BKMS_CLI_BIN"), //nolint:gosec // 固定执行被测二进制
		"app", "instance", "port-forward", fmt.Sprintf("%d:%s", port, ts.Getenv("BKMS_PF_REMOTE_PORT")),
		"--app", ts.Getenv("BKMS_APP_ID"), "--env", ts.Getenv("BKMS_ENV_NAME"), "--instance", args[0])
	cmd.Env = e2eutil.CommandEnv(ts.Getenv(e2eutil.ConfigEnvKey))
	cmd.Stdout, cmd.Stderr = out, out
	ts.Check(cmd.Start())
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	ts.Defer(func() { stopProcess(cmd, done) })

	if !waitOutput(out, done, time.Minute, "forwarding established") {
		ts.Fatalf("portforward: listener not established:\n%s", out.String())
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
	if err != nil {
		ts.Fatalf("portforward: dial local listener: %v\n%s", err, out.String())
	}
	defer conn.Close()

	// 成功输出 handling connection，失败输出 port-forward connection failed
	waitOutput(out, done, 30*time.Second, "handling connection", "port-forward connection failed")
	got := out.String()
	if strings.Contains(got, "port-forward connection failed") || !strings.Contains(got, "handling connection") {
		ts.Fatalf("portforward: tunnel not established:\n%s", got)
	}
}

// cmdAPIError 断言上一条命令的输出是服务端返回的指定状态码与文案（字面量匹配）：apierror <status> <message>...
// 需紧跟 `! exec`。本地参数错误说明请求没有发到服务端，判失败。
// stdout 与 stderr 合并检查：1.0.3 之前的版本把错误输出到 stdout。
func cmdAPIError(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: apierror <status> <message>...")
	}
	out := ts.ReadFile("stdout") + ts.ReadFile("stderr")
	for _, m := range localFailureMarkers {
		if strings.Contains(out, m) {
			ts.Fatalf("apierror: command failed locally (incompatible flag/CLI), not an API error:\n%s", out)
		}
	}
	if status := "[" + args[0] + "]"; !strings.Contains(out, status) {
		ts.Fatalf("apierror: expected API status %s in output:\n%s", status, out)
	}
	for _, msg := range args[1:] {
		if !strings.Contains(out, msg) {
			ts.Fatalf("apierror: expected %q in output:\n%s", msg, out)
		}
	}
}

// cmdExecAllow 执行命令但不以退出码判定成败，由后续断言检查输出：execallow <cmd> <args...>
// 用于退出码非 0 也可能是业务结果的命令（如 precheck 未通过）。
func cmdExecAllow(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) == 0 {
		ts.Fatalf("usage: execallow <cmd> <args...>")
	}
	err := ts.Exec(args[0], args[1:]...)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		ts.Logf("[%v]", err)
	default:
		ts.Fatalf("execallow: %v", err)
	}
}

// cmdCapture 从上一条命令的 stdout 中提取正则第一个分组写入变量：capture <VAR> <regexp>
func cmdCapture(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: capture <VAR> <regexp>")
	}
	re, err := regexp.Compile(args[1])
	ts.Check(err)
	stdout := ts.ReadFile("stdout")
	m := re.FindStringSubmatch(stdout)
	if len(m) < 2 || m[1] == "" {
		ts.Fatalf("capture: no match for %q in stdout:\n%s", args[1], stdout)
	}
	ts.Setenv(args[0], m[1])
}

// cmdExpand 展开模板文件中的 $VAR / ${VAR} 后写入目标文件：expand <src> <dst>
// txtar 内嵌文件不展开变量，含动态值的文件用它生成；引用的变量为空时判失败。
func cmdExpand(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: expand <src> <dst>")
	}
	var missing []string
	content := os.Expand(ts.ReadFile(args[0]), func(key string) string {
		v := ts.Getenv(key)
		if v == "" {
			missing = append(missing, key)
		}
		return v
	})
	if len(missing) > 0 {
		ts.Fatalf("expand: empty variables in %s: %s", args[0], strings.Join(missing, ", "))
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[1]), []byte(content), 0o600))
}

// waitOutput 等待输出包含任一子串；进程退出或超时返回 false。
func waitOutput(out *syncBuffer, done <-chan struct{}, timeout time.Duration, subs ...string) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		got := out.String()
		for _, sub := range subs {
			if strings.Contains(got, sub) {
				return true
			}
		}
		select {
		case <-done:
			return false
		case <-time.After(200 * time.Millisecond):
		}
	}
	return false
}

// stopProcess 先中断，5 秒内未退出则强制结束。
func stopProcess(cmd *exec.Cmd, done <-chan struct{}) {
	_ = cmd.Process.Signal(os.Interrupt)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

// freeLocalPort 返回一个空闲的本地端口。
func freeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}
