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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/e2e-compat/internal/manifest"
)

// versionRegexp 匹配 `bkms-cli version` 的输出。
var versionRegexp = regexp.MustCompile(`(?m)^Version:\s*(\S+)\s*$`)

// compatContext 被测版本、命令清单与脚本索引。
type compatContext struct {
	cfg      *envConfig
	ver      manifest.Version
	manifest []string
	// scripts 命令到 txtar 脚本路径的索引
	scripts map[string]string
}

// loadCompatContext 加载环境变量、被测版本、命令清单与脚本索引。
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

	// 版本优先取 BKMS_CLI_VERSION，否则解析 version 输出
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
	ver, err := manifest.ParseVersion(verStr)
	if err != nil {
		return nil, fmt.Errorf("parse version %q: %w", verStr, err)
	}

	// 累积各版本增量清单
	cmds, err := manifest.Load("manifests", ver)
	if err != nil {
		return nil, err
	}
	if len(cmds) == 0 {
		return nil, fmt.Errorf("manifest for v%s is empty", ver.Raw)
	}
	scripts, err := indexScripts("scripts")
	if err != nil {
		return nil, fmt.Errorf("index scripts: %w", err)
	}
	ctx := &compatContext{
		cfg:      cfg,
		ver:      ver,
		manifest: cmds,
		scripts:  scripts,
	}
	return ctx, nil
}

// runBinary 直接执行被测二进制（用于解析版本）。
func runBinary(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...) //nolint:gosec // 测试内固定执行被测二进制
	out, err := cmd.CombinedOutput()
	return string(out), err
}
