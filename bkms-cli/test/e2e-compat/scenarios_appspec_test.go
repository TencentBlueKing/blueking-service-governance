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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("app app-cfg-file / appspec commands", func() {
	commandIt("app app-cfg-file edit", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-edit")
		out := s.mustOK("app", "app-cfg-file", "edit", "--app", id,
			"-f", s.writeFile("cfg.yaml", "server:\n  port: 8081\n"))
		s.expectContains(out, "updated successfully")
	})
	commandIt("app app-cfg-file view", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-view")
		out := s.mustOK("app", "app-cfg-file", "view", "--app", id, "-o", "json")
		s.expectContains(out, `"name"`)
	})
	commandIt("app app-cfg-file list-versions", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-list")
		s.mustOK("app", "app-cfg-file", "edit", "--app", id,
			"-f", s.writeFile("cfg.yaml", "server:\n  port: 8081\n"))
		out := s.mustOK("app", "app-cfg-file", "list-versions", "--app", id, "-o", "json")
		s.expectContains(out, `"version"`)
	})
	commandIt("app app-cfg-file view-version", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-viewver")
		s.mustOK("app", "app-cfg-file", "edit", "--app", id,
			"-f", s.writeFile("cfg.yaml", "server:\n  port: 8081\n"))
		out := s.mustOK("app", "app-cfg-file", "view-version", "--app", id, "--version", "2", "-o", "json")
		s.expectContains(out, "8081")
	})
	commandIt("app app-cfg-file rollback-version", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-rollback")
		s.mustOK("app", "app-cfg-file", "edit", "--app", id,
			"-f", s.writeFile("cfg.yaml", "server:\n  port: 8081\n"))
		out := s.mustOK("app", "app-cfg-file", "rollback-version", "--app", id, "--version", "1")
		s.expectContains(out, "rolled back successfully")
	})
	commandIt("app app-cfg-file delete-version", func(s *compatSuite) {
		id := s.createTempApp("compat-cfg-delver")
		s.mustOK("app", "app-cfg-file", "edit", "--app", id,
			"-f", s.writeFile("cfg.yaml", "server:\n  port: 8081\n"))
		// 版本 2 为当前生效版本，删除非当前版本 1
		out := s.mustOK("app", "app-cfg-file", "delete-version", "--app", id, "--version", "1")
		s.expectContains(out, "deleted successfully")
	})
	commandIt("app appspec view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "view", "--app", s.appID, "-o", "json")
		s.expectContains(out, "startCommand")
	})
	commandIt("app appspec annotations view", func(s *compatSuite) {
		// 先写入配置再查看，断言返回的 JSON 确实包含写入的注解值
		id := s.createTempApp("compat-ann-view")
		s.mustOK("app", "appspec", "annotations", "edit", "--app", id,
			"-f", fixturePath("annotations-annotations.yaml"))
		out := s.mustOK("app", "appspec", "annotations", "view", "--app", id, "-o", "json")
		obj := s.expectJSONObject(out)
		ann, ok := obj["annotations"].(map[string]any)
		ExpectWithOffset(1, ok).To(BeTrue(), "expected annotations map, got:\n%s", out)
		ExpectWithOffset(1, ann).To(HaveKeyWithValue("e2e-test", "true"))
	})
	commandIt("app appspec annotations edit", func(s *compatSuite) {
		id := s.createTempApp("compat-ann-edit")
		s.mustOK(
			"app",
			"appspec",
			"annotations",
			"edit",
			"--app",
			id,
			"-f",
			fixturePath("annotations-annotations.yaml"),
		)
		s.mustOK("app", "appspec", "annotations", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("annotations-annotations.yaml"))
	})
	commandIt("app appspec annotations reset", func(s *compatSuite) {
		id := s.createTempApp("compat-ann-reset")
		s.mustOK("app", "appspec", "annotations", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("annotations-annotations.yaml"))
		s.mustOK("app", "appspec", "annotations", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec labels view", func(s *compatSuite) {
		id := s.createTempApp("compat-lbl-view")
		s.mustOK("app", "appspec", "labels", "edit", "--app", id, "-f", fixturePath("labels-labels.yaml"))
		out := s.mustOK("app", "appspec", "labels", "view", "--app", id, "-o", "json")
		obj := s.expectJSONObject(out)
		labels, ok := obj["labels"].(map[string]any)
		ExpectWithOffset(1, ok).To(BeTrue(), "expected labels map, got:\n%s", out)
		ExpectWithOffset(1, labels).To(HaveKeyWithValue("managed-by", "bkms-cli"))
	})
	commandIt("app appspec labels edit", func(s *compatSuite) {
		id := s.createTempApp("compat-lbl-edit")
		s.mustOK("app", "appspec", "labels", "edit", "--app", id, "-f", fixturePath("labels-labels.yaml"))
		s.mustOK("app", "appspec", "labels", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("labels-labels.yaml"))
	})
	commandIt("app appspec labels reset", func(s *compatSuite) {
		id := s.createTempApp("compat-lbl-reset")
		s.mustOK("app", "appspec", "labels", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("labels-labels.yaml"))
		s.mustOK("app", "appspec", "labels", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec lifecycle view", func(s *compatSuite) {
		id := s.createTempApp("compat-lc-view")
		s.mustOK("app", "appspec", "lifecycle", "edit", "--app", id, "-f", fixturePath("lifecycle-lifecycle.yaml"))
		out := s.mustOK("app", "appspec", "lifecycle", "view", "--app", id, "-o", "json")
		obj := s.expectJSONObject(out)
		ExpectWithOffset(1, obj).To(HaveKey("preStop"))
		ExpectWithOffset(1, obj).To(HaveKey("postStart"))
	})
	commandIt("app appspec lifecycle edit", func(s *compatSuite) {
		id := s.createTempApp("compat-lc-edit")
		s.mustOK("app", "appspec", "lifecycle", "edit", "--app", id, "-f", fixturePath("lifecycle-lifecycle.yaml"))
		s.mustOK("app", "appspec", "lifecycle", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("lifecycle-lifecycle-env.yaml"))
	})
	commandIt("app appspec lifecycle reset", func(s *compatSuite) {
		id := s.createTempApp("compat-lc-reset")
		s.mustOK("app", "appspec", "lifecycle", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("lifecycle-lifecycle-env.yaml"))
		s.mustOK("app", "appspec", "lifecycle", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec probe view", func(s *compatSuite) {
		id := s.createTempApp("compat-probe-view")
		s.mustOK("app", "appspec", "probe", "edit", "--app", id, "-f", fixturePath("probe-probe.yaml"))
		out := s.mustOK("app", "appspec", "probe", "view", "--app", id, "-o", "json")
		obj := s.expectJSONObject(out)
		ExpectWithOffset(1, obj).To(HaveKey("liveness"))
	})
	commandIt("app appspec probe edit", func(s *compatSuite) {
		id := s.createTempApp("compat-probe-edit")
		s.mustOK("app", "appspec", "probe", "edit", "--app", id, "-f", fixturePath("probe-probe.yaml"))
		s.mustOK("app", "appspec", "probe", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("probe-probe-env.yaml"))
	})
	commandIt("app appspec probe reset", func(s *compatSuite) {
		id := s.createTempApp("compat-probe-reset")
		s.mustOK("app", "appspec", "probe", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("probe-probe-env.yaml"))
		s.mustOK("app", "appspec", "probe", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec resources view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "resources", "view", "--app", s.appID, "-o", "json")
		s.expectContains(out, "replicas")
	})
	commandIt("app appspec resources edit", func(s *compatSuite) {
		id := s.createTempApp("compat-res-edit")
		s.mustOK("app", "appspec", "resources", "edit", "--app", id, "-f", fixturePath("resources-resources.yaml"))
		out := s.mustOK("app", "appspec", "resources", "view", "--app", id, "-o", "json")
		s.expectContains(out, `"replicas":5`)
	})
	commandIt("app appspec resources reset", func(s *compatSuite) {
		id := s.createTempApp("compat-res-reset")
		s.mustOK("app", "appspec", "resources", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("resources-resources.yaml"))
		s.mustOK("app", "appspec", "resources", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec start-command view", func(s *compatSuite) {
		id := s.createTempApp("compat-sc-view")
		s.mustOK("app", "appspec", "start-command", "edit", "--app", id,
			"-f", fixturePath("start-command-start-command.yaml"))
		out := s.mustOK("app", "appspec", "start-command", "view", "--app", id)
		s.expectContains(out, "Command:")
		s.expectContains(out, "container-start.sh")
	})
	commandIt("app appspec start-command edit", func(s *compatSuite) {
		id := s.createTempApp("compat-sc-edit")
		s.mustOK("app", "appspec", "start-command", "edit", "--app", id,
			"-f", fixturePath("start-command-start-command.yaml"))
		out := s.mustOK("app", "appspec", "start-command", "view", "--app", id)
		s.expectContains(out, "container-start.sh")
	})
	commandIt("app appspec underlay-ip view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "underlay-ip", "view", "--app", s.appID, "-o", "json")
		s.expectContains(out, "enabled")
	})
	commandIt("app appspec underlay-ip enable", func(s *compatSuite) {
		id := s.createTempApp("compat-uip-enable")
		s.mustOK("app", "appspec", "underlay-ip", "enable", "--app", id)
		out := s.mustOK("app", "appspec", "underlay-ip", "view", "--app", id, "-o", "json")
		s.expectContains(out, `"enabled":true`)
	})
	commandIt("app appspec underlay-ip disable", func(s *compatSuite) {
		id := s.createTempApp("compat-uip-disable")
		s.mustOK("app", "appspec", "underlay-ip", "enable", "--app", id)
		s.mustOK("app", "appspec", "underlay-ip", "disable", "--app", id)
		out := s.mustOK("app", "appspec", "underlay-ip", "view", "--app", id, "-o", "json")
		s.expectContains(out, `"enabled":false`)
	})
	commandIt("app appspec underlay-ip reset", func(s *compatSuite) {
		id := s.createTempApp("compat-uip-reset")
		s.mustOK("app", "appspec", "underlay-ip", "enable", "--app", id, "--env", s.cfg.EnvName)
		s.mustOK("app", "appspec", "underlay-ip", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec update-strategy view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "update-strategy", "view", "--app", s.appID, "-o", "json")
		s.expectContains(out, "maxSurge")
	})
	commandIt("app appspec update-strategy edit", func(s *compatSuite) {
		id := s.createTempApp("compat-us-edit")
		s.mustOK("app", "appspec", "update-strategy", "edit", "--app", id,
			"-f", fixturePath("update-strategy-update-strategy.yaml"))
		out := s.mustOK("app", "appspec", "update-strategy", "view", "--app", id, "-o", "json")
		s.expectContains(out, "50%")
	})
	commandIt("app appspec update-strategy reset", func(s *compatSuite) {
		id := s.createTempApp("compat-us-reset")
		s.mustOK("app", "appspec", "update-strategy", "edit", "--app", id, "--env", s.cfg.EnvName,
			"-f", fixturePath("update-strategy-update-strategy.yaml"))
		s.mustOK("app", "appspec", "update-strategy", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec dev-mode view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "dev-mode", "view", "--app", s.appID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, "enabled")
	})
	commandIt("app appspec dev-mode enable", func(s *compatSuite) {
		id := s.createTempApp("compat-dm-enable")
		s.mustOK("app", "appspec", "dev-mode", "enable", "--app", id, "--env", s.cfg.EnvName)
		out := s.mustOK("app", "appspec", "dev-mode", "view", "--app", id, "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, `"enabled":true`)
	})
	commandIt("app appspec dev-mode disable", func(s *compatSuite) {
		id := s.createTempApp("compat-dm-disable")
		s.mustOK("app", "appspec", "dev-mode", "enable", "--app", id, "--env", s.cfg.EnvName)
		s.mustOK("app", "appspec", "dev-mode", "disable", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app appspec dev-mode reset", func(s *compatSuite) {
		id := s.createTempApp("compat-dm-reset")
		s.mustOK("app", "appspec", "dev-mode", "enable", "--app", id, "--env", s.cfg.EnvName)
		s.mustOK("app", "appspec", "dev-mode", "reset", "--app", id, "--env", s.cfg.EnvName)
	})
})
