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

// Package e2ecompat_test 提供 bkms-cli 历史版本兼容性 API E2E 测试。
// 每个历史版本使用其 GitHub Release 产物（仅 linux/amd64）真实调用测试环境 API，
// 逐条覆盖 manifests/v<版本>.txt 中冻结的全部可执行命令。
// 运行方式与环境变量见 README.md。
package e2ecompat_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"
)

// envConfig 从环境变量读取的兼容性测试配置。
type envConfig struct {
	APIUrl      string `env:"BKMS_API_URL,required"`
	Username    string `env:"BKMS_USERNAME,required"`
	Token       string `env:"BKMS_TOKEN,required"`
	WorkspaceID string `env:"BKMS_WORKSPACE_ID,required"`
	AppID       string `env:"BKMS_APP_ID,required"`
	EnvName     string `env:"BKMS_ENV_NAME,required"`

	// CLI 被测产物路径（必填）
	Bin string `env:"BKMS_CLI_BIN,required"`
	// Version 被测版本号（如 1.0.1）；未设置时从 `bkms-cli version` 输出解析
	Version string `env:"BKMS_CLI_VERSION"`
	// ClusterID 创建临时环境时使用的集群 ID（可选）；未设置时从被测环境的 cluster 字段解析
	ClusterID string `env:"BKMS_CLUSTER_ID"`
}

// loadEnvConfig 解析并校验必填环境变量。
func loadEnvConfig() (*envConfig, error) {
	cfg := new(envConfig)
	fields := []struct {
		key string
		dst *string
	}{
		{"BKMS_API_URL", &cfg.APIUrl},
		{"BKMS_USERNAME", &cfg.Username},
		{"BKMS_TOKEN", &cfg.Token},
		{"BKMS_WORKSPACE_ID", &cfg.WorkspaceID},
		{"BKMS_APP_ID", &cfg.AppID},
		{"BKMS_ENV_NAME", &cfg.EnvName},
		{"BKMS_CLI_BIN", &cfg.Bin},
		{"BKMS_CLI_VERSION", &cfg.Version},
		{"BKMS_CLUSTER_ID", &cfg.ClusterID},
	}
	var missing []string
	for _, f := range fields {
		v := strings.TrimSpace(os.Getenv(f.key))
		if v == "" {
			if f.key == "BKMS_CLI_VERSION" || f.key == "BKMS_CLUSTER_ID" {
				continue
			}
			missing = append(missing, f.key)
		}
		*f.dst = v
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env vars: %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// configFile 写入 CLI 配置的 yaml 结构（字段名与 bkms-cli 配置一致）。
type configFile struct {
	BkmsBaseURL string `yaml:"bkmsBaseUrl"`
	Username    string `yaml:"username,omitempty"`
	AccessToken string `yaml:"accessToken,omitempty"`
	Defaults    struct {
		WorkspaceID string `yaml:"workspaceID,omitempty"`
	} `yaml:"defaults,omitempty"`
}

// writeConfig 生成隔离的 CLI 配置文件，避免污染 ~/.bkms。
func writeConfig(workDir string, cfg *envConfig, authenticated bool) (string, error) {
	c := &configFile{BkmsBaseURL: cfg.APIUrl}
	if authenticated {
		c.Username = cfg.Username
		c.AccessToken = cfg.Token
		c.Defaults.WorkspaceID = cfg.WorkspaceID
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}
	p := filepath.Join(workDir, "bkms-compat-config.yaml")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	return p, nil
}

// versionRegexp 匹配 `bkms-cli version` 的输出。
var versionRegexp = regexp.MustCompile(`(?m)^Version:\s*(\S+)\s*$`)

// version 语义化版本号，仅比较 major.minor.patch。
type version struct {
	raw                 string
	major, minor, patch int
}

// parseVersion 解析 "1.0.7" 形式的版本号。
func parseVersion(raw string) (version, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
	v := version{raw: raw}
	n, err := fmt.Sscanf(raw, "%d.%d.%d", &v.major, &v.minor, &v.patch)
	if err != nil || n != 3 {
		return v, fmt.Errorf("invalid version %q", raw)
	}
	return v, nil
}

// atLeast 判断当前版本是否 >= major.minor.patch。
func (v version) atLeast(major, minor, patch int) bool {
	if v.major != major {
		return v.major > major
	}
	if v.minor != minor {
		return v.minor > minor
	}
	return v.patch >= patch
}

// compatContext 保存树构建阶段即可确定的测试上下文（版本、冻结命令清单）。
type compatContext struct {
	cfg         *envConfig
	ver         version
	manifest    []string
	manifestSet map[string]bool
}

// hasCommand 判断当前版本冻结清单是否包含指定命令。
func (c *compatContext) hasCommand(cmd string) bool {
	return c.manifestSet[cmd]
}

// loadCompatContext 读取环境变量、校验二进制、解析被测版本并加载冻结命令清单。
// 在 Ginkgo 树构建前调用，以便按清单动态注册 It。
func loadCompatContext() (*compatContext, error) {
	cfg, err := loadEnvConfig()
	if err != nil {
		return nil, fmt.Errorf("load env config: %w", err)
	}
	absBin, err := filepath.Abs(cfg.Bin)
	if err != nil {
		return nil, fmt.Errorf("resolve binary: %w", err)
	}
	if _, statErr := os.Stat(absBin); statErr != nil {
		return nil, fmt.Errorf("BKMS_CLI_BIN=%q not found: %w", cfg.Bin, statErr)
	}
	cfg.Bin = absBin

	// 解析被测版本：优先 BKMS_CLI_VERSION，否则解析二进制 version 输出
	verStr := cfg.Version
	if verStr == "" {
		out, runErr := runBinary(absBin, "version")
		if runErr != nil {
			return nil, fmt.Errorf("run `bkms-cli version`: %w\noutput: %s", runErr, out)
		}
		m := versionRegexp.FindStringSubmatch(out)
		if len(m) != 2 {
			return nil, fmt.Errorf("cannot parse version from output: %q", out)
		}
		verStr = m[1]
	}
	ver, err := parseVersion(verStr)
	if err != nil {
		return nil, fmt.Errorf("parse version %q: %w", verStr, err)
	}

	// 每个版本都执行其完整冻结命令清单（包含继承自历史版本的全部命令）
	manifest, err := readManifestFile(fmt.Sprintf("v%s.txt", ver.raw))
	if err != nil {
		return nil, err
	}
	if len(manifest) == 0 {
		return nil, fmt.Errorf("manifest v%s.txt is empty", ver.raw)
	}
	ctx := &compatContext{
		cfg:         cfg,
		ver:         ver,
		manifest:    manifest,
		manifestSet: make(map[string]bool, len(manifest)),
	}
	for _, cmd := range manifest {
		ctx.manifestSet[cmd] = true
	}
	return ctx, nil
}

// readManifestFile 读取 manifests 目录下的清单文件，忽略空行与 # 注释。
func readManifestFile(name string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join("manifests", name))
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", name, err)
	}
	var cmds []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cmds = append(cmds, line)
	}
	return cmds, nil
}

// runBinary 直接执行被测二进制（用于树构建阶段解析版本）。
func runBinary(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...) //nolint:gosec // 测试内固定执行被测二进制
	out, err := cmd.CombinedOutput()
	return string(out), err
}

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
		unique:   fmt.Sprintf("compat-%d", time.Now().Unix()),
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

// mustOK 断言命令退出码为 0，返回输出。
func (s *compatSuite) mustOK(args ...string) string {
	out, err := s.run(args...)
	ExpectWithOffset(1, err).NotTo(HaveOccurred(),
		"command failed: bkms-cli %s\nerr: %v\noutput:\n%s", strings.Join(args, " "), err, out)
	return out
}

// mustFail 断言命令退出码非 0，返回输出。
func (s *compatSuite) mustFail(args ...string) string {
	out, err := s.run(args...)
	ExpectWithOffset(1, err).To(HaveOccurred(),
		"expected failure but succeeded: bkms-cli %s\noutput:\n%s", strings.Join(args, " "), out)
	return out
}

// acceptAPIError 断言命令未因本地参数/未知命令失败：要么成功，要么返回了服务端响应（如 [400]/[404]/[500]）。
// 用于依赖特定服务端状态或真实外部资源的写命令。
func (s *compatSuite) acceptAPIError(args ...string) string {
	out, err := s.run(args...)
	if err == nil {
		return out
	}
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
	apiErrMarkers := []string{"[400]", "[401]", "[403]", "[404]", "[409]", "[500]", "not found"}
	hasAPI := false
	for _, m := range apiErrMarkers {
		if strings.Contains(out, m) {
			hasAPI = true
			break
		}
	}
	if !hasAPI {
		s.fatalf("command failed without an API error response: bkms-cli %s\nerr: %v\noutput:\n%s",
			strings.Join(args, " "), err, out)
	}
	return out
}

// writeFile 在临时工作目录写入 fixture 文件并返回路径。
func (s *compatSuite) writeFile(name, content string) string {
	p := filepath.Join(s.workDir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		s.fatalf("write fixture %s: %v", name, err)
	}
	return p
}

// appSpec 返回适配当前版本的 App 创建 spec。
// 1.0.7 起使用 framework/language/frameworkConfigFile，之前使用 type: trpc + trpcSpec。
func (s *compatSuite) appSpec(name string) string {
	if s.ver.atLeast(1, 0, 7) {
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

// appSeq 用于生成同一测试内多个临时 App 的唯一名称。
var appSeq int

// createTempApp 创建一个本用例独享的临时 App，并注册清理。
// 返回 app ID（服务端生成的 <name>-<suffix>）。
func (s *compatSuite) createTempApp(prefix string) string {
	id := s.createTempAppRaw(prefix)
	DeferCleanup(func() { s.cleanupApp(id) })
	return id
}

// createTempAppRaw 创建临时 App 但不注册清理（供 BeforeSuite 中准备共享资源使用）。
func (s *compatSuite) createTempAppRaw(prefix string) string {
	appSeq++
	name := fmt.Sprintf("%s-%s-%d", prefix, s.unique, appSeq)
	specPath := s.writeFile(fmt.Sprintf("%s-spec.yaml", name), s.appSpec(name))
	out := s.mustOK("app", "create", "-f", specPath)
	id := extractAppID(out)
	if id == "" {
		// 兜底：按名称从列表查询
		listOut := s.mustOK("app", "list", "-o", "json")
		id = lookupAppIDByName(listOut, name)
	}
	if id == "" {
		s.fatalf("cannot determine app ID after create:\n%s", out)
	}
	return id
}

// cleanupApp 清理临时 App 及其活跃部署；失败仅记录，不覆盖测试结论。
func (s *compatSuite) cleanupApp(id string) {
	// 先尝试删除可能存在的部署，否则 app delete 会被服务端拒绝
	_, _ = s.rawRun(nil, "app", "deploy", "delete", "--app", id, "--env", s.cfg.EnvName, "--yes")
	_, _ = s.rawRun(nil, "app", "delete", "--app", id, "--yes")
}

// extractAppID 从 `app create` 输出中解析 ID（形如 "  ID:   name-xxxxxx"）。
func extractAppID(out string) string {
	re := regexp.MustCompile(`(?m)^\s*ID:\s+(\S+)\s*$`)
	if m := re.FindStringSubmatch(out); len(m) == 2 {
		return m[1]
	}
	return ""
}

// lookupAppIDByName 从 `app list -o json` 输出中按 name 查找 id。
func lookupAppIDByName(listJSON, name string) string {
	re := regexp.MustCompile(`"id"\s*:\s*"([^"]+)"\s*,\s*"name"\s*:\s*"` + regexp.QuoteMeta(name) + `"`)
	if m := re.FindStringSubmatch(listJSON); len(m) == 2 {
		return m[1]
	}
	return ""
}

// firstDashboardUID 从 `workspace dashboard list -o json` 取第一个 uid。
func (s *compatSuite) firstDashboardUID() string {
	out := s.mustOK("workspace", "dashboard", "list", "-o", "json")
	re := regexp.MustCompile(`"uid"\s*:\s*"([^"]+)"`)
	m := re.FindStringSubmatch(out)
	if len(m) != 2 {
		s.fatalf("no dashboard uid in output:\n%s", out)
	}
	return m[1]
}
