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
	cryptorand "crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// compatSuite 持有单次兼容性测试的上下文与辅助方法。
type compatSuite struct {
	cfg      *envConfig
	ver      version
	cfgPath  string
	workDir  string
	unique   string
	manifest []string
	appID    string // 本版本专用临时 App（已清理）
}

// newUniqueSuffix 生成进程间不冲突的唯一后缀（Ginkgo 多进程并行时各自独立）。
// 末尾保留 6 位字母数字，供 shortName 截取后拼接唯一短名称。
func newUniqueSuffix() string {
	buf := make([]byte, 2)
	_, _ = cryptorand.Read(buf)
	return fmt.Sprintf("compat-%04d%x", time.Now().Unix()%10000, buf)
}

// newSuite 初始化测试上下文：写隔离配置、登录并设置默认 workspace。
func newSuite(ctx *compatContext) (*compatSuite, error) {
	workDir, err := os.MkdirTemp("", "bkms-e2e-compat-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	s := &compatSuite{
		cfg:      ctx.cfg,
		ver:      ctx.ver,
		workDir:  workDir,
		unique:   newUniqueSuffix(),
		manifest: ctx.manifest,
	}

	cfgPath, err := writeConfig(workDir, ctx.cfg, false)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return nil, fmt.Errorf("write config: %w", err)
	}
	s.cfgPath = cfgPath
	if out, runErr := s.run("login", "--access-token", ctx.cfg.Token); runErr != nil {
		_ = os.RemoveAll(workDir)
		return nil, fmt.Errorf("login failed: %w\noutput:\n%s", runErr, out)
	}
	if out, runErr := s.run("workspace", "set", ctx.cfg.WorkspaceID); runErr != nil {
		_ = os.RemoveAll(workDir)
		return nil, fmt.Errorf("workspace set failed: %w\noutput:\n%s", runErr, out)
	}
	return s, nil
}

// env 构造带隔离配置文件的子进程环境（过滤外部已有的 BKMS_CLI_CONFIG，避免重复）。
func (s *compatSuite) env(extra ...string) []string {
	base := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "BKMS_CLI_CONFIG=") {
			continue
		}
		base = append(base, kv)
	}
	base = append(base, "BKMS_CLI_CONFIG="+s.cfgPath)
	return append(base, extra...)
}

// rawRun 执行 bkms-cli 命令并返回合并输出与错误。
func (s *compatSuite) rawRun(extraEnv []string, args ...string) (string, error) {
	ctxTimeout := 120 * time.Second
	cmd := exec.Command(s.cfg.Bin, args...) //nolint:gosec // 测试内固定执行被测二进制
	cmd.Env = s.env(extraEnv...)
	cmd.Dir = s.workDir
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return out.String(), err
	case <-time.After(ctxTimeout):
		_ = cmd.Process.Kill()
		<-done
		return out.String(), fmt.Errorf("command timed out after %s", ctxTimeout)
	}
}

// syncBuffer 并发安全的输出缓冲，供后台进程写入、测试读取。
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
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

// bgProc 后台运行的 bkms-cli 进程（用于 port-forward 等长驻命令）。
type bgProc struct {
	s    *compatSuite
	args []string
	cmd  *exec.Cmd
	out  *syncBuffer
	done chan struct{}
}

// startBackground 在后台启动 bkms-cli 命令，并注册清理（结束进程）。
func (s *compatSuite) startBackground(args ...string) *bgProc {
	p := &bgProc{s: s, args: args, out: &syncBuffer{}, done: make(chan struct{})}
	p.cmd = exec.Command(s.cfg.Bin, args...) //nolint:gosec // 测试内固定执行被测二进制
	p.cmd.Env = s.env()
	p.cmd.Dir = s.workDir
	p.cmd.Stdout = p.out
	p.cmd.Stderr = p.out
	if err := p.cmd.Start(); err != nil {
		s.fatalf("start background command bkms-cli %s: %v", strings.Join(args, " "), err)
	}
	go func() {
		_ = p.cmd.Wait()
		close(p.done)
	}()
	DeferCleanup(p.stop)
	return p
}

// output 返回进程当前的合并输出。
func (p *bgProc) output() string {
	return p.out.String()
}

// waitFor 等待输出中出现指定子串；进程提前退出或超时都判失败。
func (p *bgProc) waitFor(substr string, timeout time.Duration) {
	deadline := time.After(timeout)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		if strings.Contains(p.output(), substr) {
			return
		}
		select {
		case <-p.done:
			if strings.Contains(p.output(), substr) {
				return
			}
			p.s.fatalf("bkms-cli %s exited before printing %q:\n%s", strings.Join(p.args, " "), substr, p.output())
		case <-deadline:
			p.s.fatalf("timed out after %s waiting for %q: bkms-cli %s\noutput:\n%s",
				timeout, substr, strings.Join(p.args, " "), p.output())
		case <-tick.C:
		}
	}
}

// stop 先发送中断信号让进程正常退出，超时后强制结束。
func (p *bgProc) stop() {
	select {
	case <-p.done:
		return
	default:
	}
	_ = p.cmd.Process.Signal(os.Interrupt)
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// run 执行命令，不因退出码失败。
func (s *compatSuite) run(args ...string) (string, error) {
	return s.rawRun(nil, args...)
}

// runWithConfig 使用指定配置文件执行命令（用于 login/logout/workspace set 等会改配置的命令）。
func (s *compatSuite) runWithConfig(cfgPath string, args ...string) (string, error) {
	orig := s.cfgPath
	s.cfgPath = cfgPath
	defer func() { s.cfgPath = orig }()
	return s.rawRun(nil, args...)
}

// fatalf 在当前 Ginkgo 规格中标记失败并终止。
func (s *compatSuite) fatalf(format string, args ...any) {
	Fail(fmt.Sprintf(format, args...), 1)
}

// skipf 显式跳过当前规格，表示测试环境缺少前置条件，不能据此判定兼容性。
func (s *compatSuite) skipf(format string, args ...any) {
	Skip(fmt.Sprintf(format, args...))
}

// mustOK 断言命令退出码为 0，返回输出。
func (s *compatSuite) mustOK(args ...string) string {
	out, err := s.run(args...)
	ExpectWithOffset(1, err).NotTo(HaveOccurred(),
		"command failed: bkms-cli %s\nerr: %v\noutput:\n%s", strings.Join(args, " "), err, out)
	return out
}

// expectAPIError 断言命令失败，并且服务端返回了指定的 HTTP 状态码与业务错误文案。
// 这是严格的负向断言：其他状态码（例如服务端 5xx 或认证失败）以及本地参数解析错误都会判定失败。
func (s *compatSuite) expectAPIError(status int, substr string, args ...string) string {
	out, err := s.run(args...)
	ExpectWithOffset(1, err).To(HaveOccurred(),
		"expected API error [%d], but command succeeded: bkms-cli %s\noutput:\n%s",
		status, strings.Join(args, " "), out)
	localFailureMarkers := []string{
		"unknown command",
		"unknown flag",
		"unknown shorthand flag",
		"required flag(s)",
		"accepts ",
		"requires at least",
		"invalid argument",
		"flag needs an argument",
	}
	for _, m := range localFailureMarkers {
		if strings.Contains(out, m) {
			s.fatalf("command failed locally (incompatible flag/CLI): bkms-cli %s\noutput:\n%s",
				strings.Join(args, " "), out)
		}
	}
	ExpectWithOffset(1, out).To(ContainSubstring(fmt.Sprintf("[%d]", status)),
		"expected API status [%d]: bkms-cli %s\nerr: %v\noutput:\n%s",
		status, strings.Join(args, " "), err, out)
	if substr != "" {
		ExpectWithOffset(1, out).To(ContainSubstring(substr),
			"expected API error to contain %q: bkms-cli %s\noutput:\n%s",
			substr, strings.Join(args, " "), out)
	}
	return out
}

// expectJSON 断言输出为合法 JSON 并返回解析结果。
func (s *compatSuite) expectJSON(out string) any {
	var payload any
	ExpectWithOffset(1, json.Unmarshal([]byte(strings.TrimSpace(out)), &payload)).To(Succeed(),
		"expected valid JSON output, got:\n%s", out)
	return payload
}

// expectJSONArray 断言输出为 JSON 数组并返回数组元素。
func (s *compatSuite) expectJSONArray(out string) []any {
	payload := s.expectJSON(out)
	items, ok := payload.([]any)
	ExpectWithOffset(1, ok).To(BeTrue(), "expected JSON array output, got:\n%s", out)
	return items
}

// expectJSONArrayOrNull 断言输出为 JSON 数组或 null（服务端对空列表的两种合法表示）。
func (s *compatSuite) expectJSONArrayOrNull(out string) {
	payload := s.expectJSON(out)
	if payload == nil {
		return
	}
	_, ok := payload.([]any)
	ExpectWithOffset(1, ok).To(BeTrue(), "expected JSON array or null output, got:\n%s", out)
}

// expectJSONObject 断言输出为 JSON 对象并返回该对象。
func (s *compatSuite) expectJSONObject(out string) map[string]any {
	payload := s.expectJSON(out)
	obj, ok := payload.(map[string]any)
	ExpectWithOffset(1, ok).To(BeTrue(), "expected JSON object output, got:\n%s", out)
	return obj
}

// writeFile 在临时工作目录写入 fixture 文件并返回路径。
func (s *compatSuite) writeFile(name, content string) string {
	p := filepath.Join(s.workDir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		s.fatalf("write fixture %s: %v", name, err)
	}
	return p
}

// expectContains 断言输出包含子串。
func (s *compatSuite) expectContains(out, sub string) {
	ExpectWithOffset(1, out).To(ContainSubstring(sub))
}

// scratchConfig 复制当前认证配置到独立文件，用于会修改配置的命令。
func (s *compatSuite) scratchConfig(name string) string {
	data, err := os.ReadFile(s.cfgPath)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	p := filepath.Join(s.workDir, name)
	ExpectWithOffset(1, os.WriteFile(p, data, 0o600)).To(Succeed(), "write scratch config")
	return p
}

// mustOKWithConfig 使用指定配置文件执行并断言成功。
func (s *compatSuite) mustOKWithConfig(cfgPath string, args ...string) string {
	out, err := s.runWithConfig(cfgPath, args...)
	ExpectWithOffset(1, err).NotTo(HaveOccurred(),
		"command failed: bkms-cli %s\nerr: %v\noutput:\n%s", strings.Join(args, " "), err, out)
	return out
}
