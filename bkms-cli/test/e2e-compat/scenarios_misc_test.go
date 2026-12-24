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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("config / auth / version / update / workspace commands", func() {
	commandIt("config view", func(s *compatSuite) {
		out := s.mustOK("config", "view")
		s.expectContains(out, "bkmsBaseUrl")
	})
	commandIt("config set", func(s *compatSuite) {
		cfg := s.scratchConfig("config-set.yaml")
		if _, err := s.runWithConfig(cfg, "config", "set", "--bkms-base-url", s.cfg.APIUrl, "--if-unset"); err != nil {
			s.fatalf("config set failed: %v", err)
		}
		out := s.mustOKWithConfig(cfg, "config", "view")
		s.expectContains(out, s.cfg.APIUrl)
	})
	commandIt("login", func(s *compatSuite) {
		cfg := s.scratchConfig("login.yaml")
		out, err := s.runWithConfig(cfg, "login", "--access-token", s.cfg.Token)
		if err != nil {
			s.fatalf("login failed: %v\noutput:\n%s", err, out)
		}
		s.expectContains(out, "Success")
	})
	commandIt("logout", func(s *compatSuite) {
		cfg := s.scratchConfig("logout.yaml")
		if _, err := s.runWithConfig(cfg, "logout"); err != nil {
			s.fatalf("logout failed: %v", err)
		}
	})
	commandIt("version", func(s *compatSuite) {
		out := s.mustOK("version")
		s.expectContains(out, s.ver.raw)
	})
	commandIt("update", func(s *compatSuite) {
		// --check 只查询不安装；容忍网络失败，但不允许未知参数
		out, err := s.run("update", "--check")
		if err != nil {
			if strings.Contains(out, "unknown flag") || strings.Contains(out, "unknown shorthand flag") {
				s.fatalf("update --check flag incompatible:\n%s", out)
			}
			GinkgoWriter.Printf("update --check returned non-zero (tolerated): %v\n%s", err, out)
			return
		}
	})
	commandIt("workspace list", func(s *compatSuite) {
		out := s.mustOK("workspace", "list", "-o", "json")
		s.expectContains(out, s.cfg.WorkspaceID)
	})
	commandIt("workspace set", func(s *compatSuite) {
		cfg := s.scratchConfig("ws-set.yaml")
		if _, err := s.runWithConfig(cfg, "workspace", "set", s.cfg.WorkspaceID); err != nil {
			s.fatalf("workspace set failed: %v", err)
		}
	})
	commandIt("workspace unset", func(s *compatSuite) {
		cfg := s.scratchConfig("ws-unset.yaml")
		if _, err := s.runWithConfig(cfg, "workspace", "set", s.cfg.WorkspaceID); err != nil {
			s.fatalf("workspace set failed: %v", err)
		}
		if _, err := s.runWithConfig(cfg, "workspace", "unset"); err != nil {
			s.fatalf("workspace unset failed: %v", err)
		}
	})
	commandIt("workspace component list", func(s *compatSuite) {
		out := s.mustOK("workspace", "component", "list", "-o", "json")
		s.expectJSONArrayOrNull(out)
	})
	commandIt("workspace dashboard list", func(s *compatSuite) {
		// 监控项目未配置则 Skip，其他错误判失败
		out := s.requireMonitorReady("workspace", "dashboard", "list", "-o", "json")
		items := s.expectJSONArray(out)
		if len(items) == 0 {
			s.skipf("test environment precondition missing: workspace has no dashboard:\n%s", out)
		}
		first, ok := items[0].(map[string]any)
		ExpectWithOffset(1, ok).To(BeTrue(), "expected dashboard object, got:\n%s", out)
		ExpectWithOffset(1, first).To(HaveKey("uid"))
	})
})
