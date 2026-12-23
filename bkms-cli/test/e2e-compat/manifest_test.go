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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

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

	// 每个版本都执行其完整冻结命令清单：由各版本增量文件按版本顺序累积组合而成
	manifest, err := loadFullManifest(ver)
	if err != nil {
		return nil, err
	}
	if len(manifest) == 0 {
		return nil, fmt.Errorf("manifest for v%s is empty", ver.raw)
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

// loadFullManifest 组合截至 ver（含）的完整命令清单：
// manifests/v<版本>.txt 只记录该版本新增的命令，按版本号升序累积去重即得到完整清单。
func loadFullManifest(ver version) ([]string, error) {
	entries, err := os.ReadDir("manifests")
	if err != nil {
		return nil, fmt.Errorf("read manifests dir: %w", err)
	}
	var versions []version
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".txt") {
			continue
		}
		v, parseErr := parseVersion(strings.TrimSuffix(name, ".txt"))
		if parseErr != nil {
			return nil, fmt.Errorf("invalid manifest file name %s: %w", name, parseErr)
		}
		if ver.atLeast(v.major, v.minor, v.patch) {
			versions = append(versions, v)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		return !versions[i].atLeast(versions[j].major, versions[j].minor, versions[j].patch)
	})
	if len(versions) == 0 || versions[len(versions)-1].raw != ver.raw {
		return nil, fmt.Errorf("manifest v%s.txt not found", ver.raw)
	}

	var full []string
	seen := make(map[string]bool)
	for _, v := range versions {
		delta, readErr := readManifestFile(fmt.Sprintf("v%s.txt", v.raw))
		if readErr != nil {
			return nil, readErr
		}
		for _, cmd := range delta {
			if !seen[cmd] {
				seen[cmd] = true
				full = append(full, cmd)
			}
		}
	}
	return full, nil
}
