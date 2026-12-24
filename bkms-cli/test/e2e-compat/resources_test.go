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
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
)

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

// appSeq 用于生成同一进程内多个临时资源的唯一序号（并发安全）。
var appSeq atomic.Int64

// nextSeq 返回递增序号。
func nextSeq() int64 {
	return appSeq.Add(1)
}

// createTempApp 创建一个本用例独享的临时 App，并注册清理。
// 返回 app ID（服务端生成的 <name>-<suffix>）。
func (s *compatSuite) createTempApp(prefix string) string {
	id := s.createTempAppRaw(prefix)
	DeferCleanup(func() { s.cleanupApp(id) })
	return id
}

// createTempAppRaw 创建临时 App 但不注册清理（供 BeforeSuite 中准备共享资源使用）。
func (s *compatSuite) createTempAppRaw(prefix string) string {
	name := fmt.Sprintf("%s-%s-%d", prefix, s.unique, nextSeq())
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

// monitorNotReady 判断输出是否为测试空间监控项目未配置（BkMonitorProjectID 为空）
// 导致的前置条件错误。这不是 API 兼容性问题，而是环境准备问题：
// 调用方应显式 Skip，而不是把任意错误当作通过。
func monitorNotReady(out string) bool {
	if !strings.Contains(out, "bkMonitorProjectID is empty") {
		return false
	}
	return strings.Contains(out, "[500]") || strings.Contains(out, "[400]")
}

// requireMonitorReady 执行需要空间监控项目已配置的命令。
// 若服务端明确返回监控项目未就绪的前置条件错误，则 Skip 当前规格并输出原因；
// 其他任何失败（包括未知 5xx、认证/参数错误）都按真实失败处理。
func (s *compatSuite) requireMonitorReady(args ...string) string {
	out, err := s.run(args...)
	if err == nil {
		return out
	}
	if monitorNotReady(out) {
		s.skipf("test environment precondition missing (workspace BkMonitorProjectID is empty): "+
			"bkms-cli %s failed:\n%s", strings.Join(args, " "), out)
	}
	s.fatalf("command failed (not a known environment precondition): bkms-cli %s\nerr: %v\noutput:\n%s",
		strings.Join(args, " "), err, out)
	return ""
}

// firstDashboardUID 从 `workspace dashboard list -o json` 取第一个 uid。
// 监控项目未就绪时显式 Skip；列表为空说明空间下没有可绑定的 dashboard，也显式 Skip。
func (s *compatSuite) firstDashboardUID() string {
	out := s.requireMonitorReady("workspace", "dashboard", "list", "-o", "json")
	items := s.expectJSONArray(out)
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if uid, ok := obj["uid"].(string); ok && uid != "" {
			return uid
		}
	}
	s.skipf("test environment precondition missing: workspace has no dashboard to bind:\n%s", out)
	return ""
}

// prepareShared 准备跨场景共享的本版本临时资源（由 AfterSuite 清理）。
func (s *compatSuite) prepareShared() {
	// 共享临时 App：用于只读命令与 appspec 默认级查看
	s.appID = s.createTempAppRaw("compat-shared")
}

// fixturePath 返回 testdata 下 fixture 的绝对路径。
func fixturePath(name string) string {
	p, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		panic(err)
	}
	return p
}

// shortName 生成不超过 20 字符的短名称（环境/组件等字段有长度限制），
// 使用时间戳末 6 位 + 序号 + 调用方前缀保证唯一。
func (s *compatSuite) shortName(prefix string) string {
	ts := s.unique
	if len(ts) > 6 {
		ts = ts[len(ts)-6:]
	}
	return fmt.Sprintf("%s%s%d", prefix, ts, nextSeq())
}

// envVarKey 生成带唯一后缀的环境变量 key。
func (s *compatSuite) envVarKey(suffix string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9]`)
	base := strings.ToUpper(re.ReplaceAllString(s.unique, "_"))
	return fmt.Sprintf("COMPAT_%s_%s", base, suffix)
}

// polarisSpec 返回临时 App 使用的 polaris 配置 spec。
func polarisSpec(envName string) string {
	return fmt.Sprintf(`instanceKey: compat_polaris
polarisName: compat-probe-pol
polarisNamespace: Test
polarisToken: "fake-token"
servicePort: 8080
scopeEnvNames:
  - %s
createNewService: false
`, envName)
}

// envSpec 返回临时标准环境创建 spec，集群 ID 复用被测环境所在集群。
func envSpec(name, clusterID string) string {
	return fmt.Sprintf(`name: %s
displayName: %s
type: development
cluster:
  clusterID: %s
  clusterType: single
  namespace: %s
`, name, name, clusterID, name)
}

// clusterID 返回创建临时环境使用的集群 ID：优先取环境变量注入的 BKMS_CLUSTER_ID，
// 否则从被测环境详情中动态解析，避免在测试代码中写死真实集群 ID。
func (s *compatSuite) clusterID() string {
	if s.cfg.ClusterID != "" {
		return s.cfg.ClusterID
	}
	out := s.mustOK("env", "get", "--env", s.cfg.EnvName, "-o", "json")
	var payload struct {
		Cluster struct {
			ClusterID string `json:"clusterID"`
		} `json:"cluster"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || payload.Cluster.ClusterID == "" {
		s.fatalf("cannot resolve clusterID from env %q: %s", s.cfg.EnvName, out)
	}
	return payload.Cluster.ClusterID
}

// extractFeatureEnvName 从 `app env create` 的 YAML 输出解析 name。
func extractFeatureEnvName(out string) string {
	re := regexp.MustCompile(`(?m)^name:\s*(\S+)\s*$`)
	if m := re.FindStringSubmatch(out); len(m) == 2 {
		return m[1]
	}
	return ""
}

// extractPolarisName 从 `app polaris create` 的输出解析 Name。
func extractPolarisName(out string) string {
	re := regexp.MustCompile(`(?m)^\s*Name:\s*(\S+)\s*$`)
	if m := re.FindStringSubmatch(out); len(m) == 2 {
		return m[1]
	}
	return ""
}

// firstRunningInstance 返回 app 在 env 下第一个 Running 状态的实例 ID。
// 应用未部署或没有 Running 实例属于测试环境前置条件缺失，显式 Skip；其余失败按真实失败处理。
func (s *compatSuite) firstRunningInstance(appID, envName string) string {
	args := []string{"app", "instance", "list", "--app", appID, "--env", envName, "-o", "json"}
	out, err := s.run(args...)
	if err != nil {
		if strings.Contains(out, "[404]") && strings.Contains(out, "deploy record not found") {
			s.skipf("test environment precondition missing: app %s is not deployed in env %s:\n%s",
				appID, envName, out)
		}
		s.fatalf("command failed: bkms-cli %s\nerr: %v\noutput:\n%s", strings.Join(args, " "), err, out)
	}
	for _, item := range s.expectJSONArray(out) {
		inst, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if id, _ := inst["id"].(string); id != "" && inst["status"] == "Running" {
			return id
		}
	}
	s.skipf("test environment precondition missing: app %s has no Running instance in env %s:\n%s",
		appID, envName, out)
	return ""
}

// freeLocalPort 返回一个当前空闲的本地 TCP 端口。
func (s *compatSuite) freeLocalPort() int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.fatalf("allocate free local port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// firstWorkspaceComponentName 从 `workspace component list -o json` 取第一个组件实例名。
// 工作空间下没有可引用的组件实例时返回空串。
func (s *compatSuite) firstWorkspaceComponentName() string {
	out := s.mustOK("workspace", "component", "list", "-o", "json")
	re := regexp.MustCompile(`"name"\s*:\s*"([^"]+)"`)
	m := re.FindStringSubmatch(out)
	if len(m) != 2 {
		return ""
	}
	return m[1]
}
