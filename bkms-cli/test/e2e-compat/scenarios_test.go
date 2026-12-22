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
	"os"
	"path/filepath"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// 每个可执行叶子命令在此注册真实 API 兼容性场景。
// 名称必须与 manifests/v<版本>.txt 中的命令路径完全一致；每个版本清单内的命令都必须有场景。
var _ = Describe("bkms-cli 命令兼容性场景", Ordered, func() {
	// ---------- app app-cfg-file ----------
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

	// ---------- app appspec ----------
	commandIt("app appspec view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "view", "--app", s.appID, "-o", "json")
		s.expectContains(out, "startCommand")
	})
	commandIt("app appspec annotations view", func(s *compatSuite) {
		out := s.mustOK("app", "appspec", "annotations", "view", "--app", s.appID, "-o", "json")
		s.expectContainsAny(out, "annotations", "null")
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
		out := s.mustOK("app", "appspec", "labels", "view", "--app", s.appID, "-o", "json")
		s.expectContainsAny(out, "labels", "null")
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
		out := s.mustOK("app", "appspec", "lifecycle", "view", "--app", s.appID, "-o", "json")
		s.expectContainsAny(out, "lifecycle", "null", "preStop", "postStart", "{}")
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
		out := s.mustOK("app", "appspec", "probe", "view", "--app", s.appID, "-o", "json")
		s.expectContainsAny(out, "probe", "null", "liveness", "readiness", "startup", "{}")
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
		out := s.mustOK("app", "appspec", "start-command", "view", "--app", s.appID)
		s.expectContainsAny(out, "Command:", "Not configured")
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

	// ---------- app ----------
	commandIt("app create", func(s *compatSuite) {
		name := fmt.Sprintf("compat-create-%s", s.unique)
		out := s.mustOK("app", "create", "-f", s.writeFile("create-spec.yaml", s.appSpec(name)))
		s.expectContains(out, "App created successfully")
		id := extractAppID(out)
		if id == "" {
			id = lookupAppIDByName(s.mustOK("app", "list", "-o", "json"), name)
		}
		if id == "" {
			s.fatalf("cannot determine created app ID from output:\n%s", out)
		}
		DeferCleanup(func() { s.cleanupApp(id) })
	})
	commandIt("app delete", func(s *compatSuite) {
		id := s.createTempApp("compat-del")
		out := s.mustOK("app", "delete", "--app", id, "--yes")
		s.expectContains(out, "deleted successfully")
	})
	commandIt("app list", func(s *compatSuite) {
		out := s.mustOK("app", "list", "-o", "json")
		s.expectContains(out, s.appID)
	})
	commandIt("app get", func(s *compatSuite) {
		out := s.mustOK("app", "get", "--app", s.appID, "-o", "json")
		s.expectContains(out, s.appID)
	})
	commandIt("app build list", func(s *compatSuite) {
		out := s.mustOK("app", "build", "list", "--app", s.cfg.AppID, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app build create", func(s *compatSuite) {
		id := s.createTempApp("compat-build-create")
		// 临时 App 为 imageRegistry 镜像源，不支持 bkci 流水线构建；
		// 真实调用服务端并接受服务端返回的业务错误，确保命令/参数/请求格式兼容。
		s.acceptAPIError("app", "build", "create", "--app", id, "--branch", "main", "--image-tag", "compat-test")
	})
	commandIt("app component list", func(s *compatSuite) {
		out := s.mustOK("app", "component", "list", "--app", s.cfg.AppID, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app component create", func(s *compatSuite) {
		id := s.createTempApp("compat-cmp-create")
		name := s.shortName("cmp")
		out := s.mustOK("app", "component", "create", "--app", id, "--ref", "abc", "--name", name)
		s.expectContains(out, "referenced successfully")
	})
	commandIt("app component delete", func(s *compatSuite) {
		id := s.createTempApp("compat-cmp-delete")
		name := s.shortName("cmp")
		s.mustOK("app", "component", "create", "--app", id, "--ref", "abc", "--name", name)
		out := s.mustOK("app", "component", "delete", "--app", id, "--name", name)
		s.expectContains(out, "deleted successfully")
	})
	commandIt("app dashboard list", func(s *compatSuite) {
		out := s.mustOK("app", "dashboard", "list", "--app", s.appID, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app dashboard create", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-create")
		uid := s.firstDashboardUID()
		out := s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		s.expectContains(out, "bound successfully")
		s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
	})
	commandIt("app dashboard update", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-update")
		uid := s.firstDashboardUID()
		s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		out := s.mustOK("app", "dashboard", "update", "--app", id, "--uid", uid, "--new-uid", uid)
		s.expectContains(out, "updated successfully")
		s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
	})
	commandIt("app dashboard delete", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-delete")
		uid := s.firstDashboardUID()
		s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		out := s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
		s.expectContains(out, "unbound successfully")
	})
	commandIt("app deploy list", func(s *compatSuite) {
		out := s.mustOK("app", "deploy", "list", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app deploy create", func(s *compatSuite) {
		id := s.createTempApp("compat-deploy-create")
		out := s.mustOK("app", "deploy", "create", "--app", id, "--env", s.cfg.EnvName,
			"-f", s.writeFile("deploy.yaml", "replicas: 1\nimageTag: 202612181517\n"))
		s.expectContains(out, "Deploy created successfully")
		s.mustOK("app", "deploy", "delete", "--app", id, "--env", s.cfg.EnvName, "--yes")
	})
	commandIt("app deploy update", func(s *compatSuite) {
		id := s.createTempApp("compat-deploy-update")
		s.mustOK("app", "deploy", "create", "--app", id, "--env", s.cfg.EnvName,
			"-f", s.writeFile("deploy.yaml", "replicas: 1\nimageTag: 202612181517\n"))
		out := s.mustOK("app", "deploy", "update", "--app", id, "--env", s.cfg.EnvName,
			"-f", s.writeFile("deploy-update.yaml", "updateMode: Full\nimageTag: 202612181517\n"))
		s.expectContains(out, "Deploy updated successfully")
		s.mustOK("app", "deploy", "delete", "--app", id, "--env", s.cfg.EnvName, "--yes")
	})
	commandIt("app deploy delete", func(s *compatSuite) {
		id := s.createTempApp("compat-deploy-delete")
		s.mustOK("app", "deploy", "create", "--app", id, "--env", s.cfg.EnvName,
			"-f", s.writeFile("deploy.yaml", "replicas: 1\nimageTag: 202612181517\n"))
		out := s.mustOK("app", "deploy", "delete", "--app", id, "--env", s.cfg.EnvName, "--yes")
		s.expectContains(out, "Deployment deleted")
	})
	commandIt("app deploy precheck", func(s *compatSuite) {
		// 1.0.1-1.0.2 的 precheck 接口已被服务端移除（返回 404），
		// 接受服务端响应以验证命令/参数兼容，不要求成功。
		s.acceptAPIError("app", "deploy", "precheck", "--app", s.cfg.AppID, "--env", s.cfg.EnvName)
	})
	commandIt("app env list", func(s *compatSuite) {
		id := s.createTempApp("compat-env-list")
		out := s.mustOK("app", "env", "list", "--app", id, "-o", "json")
		_ = out
	})
	commandIt("app env create", func(s *compatSuite) {
		id := s.createTempApp("compat-env-create")
		out := s.mustOK("app", "env", "create", "--app", id, "--source-env", s.cfg.EnvName,
			"--display-name", "compat-feat")
		envName := extractFeatureEnvName(out)
		if envName == "" {
			s.fatalf("cannot parse feature env name from output:\n%s", out)
		}
		DeferCleanup(func() {
			_, _ = s.rawRun(nil, "app", "env", "delete", "--app", id, "--env", envName, "--yes")
		})
	})
	commandIt("app env delete", func(s *compatSuite) {
		id := s.createTempApp("compat-env-delete")
		out := s.mustOK("app", "env", "create", "--app", id, "--source-env", s.cfg.EnvName,
			"--display-name", "compat-feat-del")
		envName := extractFeatureEnvName(out)
		if envName == "" {
			s.fatalf("cannot parse feature env name from output:\n%s", out)
		}
		s.mustOK("app", "env", "delete", "--app", id, "--env", envName, "--yes")
	})
	commandIt("app image list", func(s *compatSuite) {
		out := s.mustOK("app", "image", "list", "--app", s.cfg.AppID, "-o", "json")
		s.expectContains(out, "repository")
	})
	commandIt("app image refresh", func(s *compatSuite) {
		out := s.mustOK("app", "image", "refresh", "--app", s.cfg.AppID)
		s.expectContainsAny(out, "Refreshed images", "already being refreshed")
	})
	commandIt("app image promote", func(s *compatSuite) {
		// 不存在的 tag：真实调用 promote 接口并返回服务端 404/tag 校验失败
		out := s.mustFail("app", "image", "promote", "--app", s.cfg.AppID, "--tag", "bkms-compat-not-exists")
		s.expectContainsAny(out, "not found", "✗", "failed")
	})
	commandIt("app instance list", func(s *compatSuite) {
		out := s.mustOK("app", "instance", "list", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app instance delete", func(s *compatSuite) {
		id := s.createTempApp("compat-inst-delete")
		// 临时 App 未部署：服务端返回 404 deploy record not found，接受服务端响应
		s.acceptAPIError("app", "instance", "delete", "--app", id, "--env", s.cfg.EnvName,
			"--instance-ids", "compat-bogus-instance", "--yes")
	})
	commandIt("app instance exec-admin-cmd", func(s *compatSuite) {
		out := s.acceptAPIError("app", "instance", "exec-admin-cmd", "--app", s.cfg.AppID,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance", "--method", "GET", "--url", "/")
		if !strings.Contains(out, "not found") && !strings.Contains(out, "[400]") && !strings.Contains(out, "[500]") {
			s.fatalf("unexpected exec-admin-cmd output:\n%s", out)
		}
	})
	commandIt("app instance list-admin-cmds", func(s *compatSuite) {
		out := s.acceptAPIError("app", "instance", "list-admin-cmds", "--app", s.cfg.AppID,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance")
		if !strings.Contains(out, "not found") && !strings.Contains(out, "[400]") && !strings.Contains(out, "[500]") {
			s.fatalf("unexpected list-admin-cmds output:\n%s", out)
		}
	})
	commandIt("app instance polaris", func(s *compatSuite) {
		out := s.acceptAPIError("app", "instance", "polaris", "--app", s.cfg.AppID,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance", "--weight", "100")
		if !strings.Contains(out, "not found") && !strings.Contains(out, "[400]") && !strings.Contains(out, "[500]") {
			s.fatalf("unexpected instance polaris output:\n%s", out)
		}
	})
	commandIt("app instance port-forward", func(s *compatSuite) {
		out := s.acceptAPIError("app", "instance", "port-forward", "18099:8080", "--app", s.cfg.AppID,
			"--env", s.cfg.EnvName, "--instance", "compat-bogus-instance")
		s.expectContainsAny(out, "not found", "not running")
	})
	commandIt("app polaris list", func(s *compatSuite) {
		out := s.mustOK("app", "polaris", "list", "--app", s.appID, "-o", "json")
		s.expectContainsAny(out, "[", "null")
	})
	commandIt("app polaris create", func(s *compatSuite) {
		id := s.createTempApp("pol")
		out := s.mustOK("app", "polaris", "create", "--app", id,
			"-f", s.writeFile("polaris.yaml", polarisSpec(s.cfg.EnvName)))
		s.expectContains(out, "created successfully")
	})
	commandIt("app polaris update", func(s *compatSuite) {
		id := s.createTempApp("pol")
		out := s.mustOK("app", "polaris", "create", "--app", id,
			"-f", s.writeFile("polaris.yaml", polarisSpec(s.cfg.EnvName)))
		name := extractPolarisName(out)
		if name == "" {
			s.fatalf("cannot parse polaris config name from output:\n%s", out)
		}
		upd := s.mustOK("app", "polaris", "update", "--app", id, "--name", name,
			"-f", s.writeFile("polaris-update.yaml", "servicePort: 9090\n"))
		s.expectContains(upd, "updated successfully")
	})
	commandIt("app polaris weight", func(s *compatSuite) {
		id := s.createTempApp("pol")
		out := s.mustOK("app", "polaris", "create", "--app", id,
			"-f", s.writeFile("polaris.yaml", polarisSpec(s.cfg.EnvName)))
		name := extractPolarisName(out)
		if name == "" {
			s.fatalf("cannot parse polaris config name from output:\n%s", out)
		}
		w := s.mustOK("app", "polaris", "weight", "--app", id, "--config", name,
			"--env", s.cfg.EnvName, "--weight", "100")
		s.expectContains(w, "weight")
	})
	commandIt("app polaris delete", func(s *compatSuite) {
		id := s.createTempApp("pol")
		out := s.mustOK("app", "polaris", "create", "--app", id,
			"-f", s.writeFile("polaris.yaml", polarisSpec(s.cfg.EnvName)))
		name := extractPolarisName(out)
		if name == "" {
			s.fatalf("cannot parse polaris config name from output:\n%s", out)
		}
		d := s.mustOK("app", "polaris", "delete", "--app", id, "--name", name)
		s.expectContains(d, "deleted successfully")
	})
	commandIt("app publish", func(s *compatSuite) {
		id := s.createTempApp("compat-publish")
		binFile := s.writeFile("publish-bin", "compat")
		// 未开启 dev-mode 时服务端返回 400 development mode is not enabled，
		// 真实调用覆盖命令、参数与请求格式。
		s.acceptAPIError("app", "publish", "--app", id, "--env", s.cfg.EnvName, "--all", "-f", binFile)
	})
	commandIt("app publish history", func(s *compatSuite) {
		// 1.0.6 之前的 history 接口路径与当前服务端不一致（404），接受服务端响应。
		s.acceptAPIError("app", "publish", "history", "--app", s.cfg.AppID, "--env", s.cfg.EnvName)
	})
	commandIt("app publish restart", func(s *compatSuite) {
		id := s.createTempApp("compat-publish-restart")
		s.acceptAPIError("app", "publish", "restart", "--app", id, "--env", s.cfg.EnvName)
	})
	commandIt("app update build-config", func(s *compatSuite) {
		id := s.createTempApp("compat-buildcfg")
		spec := `sourceType: imageRegistry
imageBuildConfig:
  name: mirrors.example.com/test/e2e-image
image:
  name: mirrors.example.com/test/e2e-image
`
		out := s.mustOK("app", "update", "build-config", "--app", id, "-f", s.writeFile("build-config.yaml", spec))
		s.expectContains(out, "Build config updated")
	})

	// ---------- config ----------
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

	// ---------- env ----------
	commandIt("env list", func(s *compatSuite) {
		out := s.mustOK("env", "list", "-o", "json")
		s.expectContains(out, s.cfg.EnvName)
	})
	commandIt("env get", func(s *compatSuite) {
		out := s.mustOK("env", "get", "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, s.cfg.EnvName)
	})
	commandIt("env create", func(s *compatSuite) {
		name := s.shortName("env")
		out := s.mustOK("env", "create", "-f", s.writeFile("env-create.yaml", envSpec(name, s.clusterID())))
		s.expectContains(out, "created successfully")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "env", "delete", "--env", name, "--yes") })
	})
	commandIt("env update", func(s *compatSuite) {
		name := s.shortName("envu")
		s.mustOK("env", "create", "-f", s.writeFile("env-create.yaml", envSpec(name, s.clusterID())))
		DeferCleanup(func() { _, _ = s.rawRun(nil, "env", "delete", "--env", name, "--yes") })
		out := s.mustOK("env", "update", "--env", name, "--display-name", "Compat Updated")
		s.expectContains(out, "updated successfully")
	})
	commandIt("env delete", func(s *compatSuite) {
		name := s.shortName("envd")
		s.mustOK("env", "create", "-f", s.writeFile("env-create.yaml", envSpec(name, s.clusterID())))
		out := s.mustOK("env", "delete", "--env", name, "--yes")
		s.expectContains(out, "deleted successfully")
	})

	// ---------- envvar ----------
	commandIt("envvar create scoped", func(s *compatSuite) {
		key := s.envVarKey("SCOPED_CREATE")
		out := s.mustOK("envvar", "create", "scoped", "--key", key, "--value", "v1", "--description", "compat")
		s.expectContains(out, "Created env var")
		s.mustOK("envvar", "delete", "scoped", "--key", key)
	})
	commandIt("envvar update scoped", func(s *compatSuite) {
		key := s.envVarKey("SCOPED_UPDATE")
		s.mustOK("envvar", "create", "scoped", "--key", key, "--value", "v1", "--description", "compat")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "scoped", "--key", key) })
		out := s.mustOK("envvar", "update", "scoped", "--key", key, "--value", "v2")
		s.expectContains(out, "Updated env var")
	})
	commandIt("envvar delete scoped", func(s *compatSuite) {
		key := s.envVarKey("SCOPED_DELETE")
		s.mustOK("envvar", "create", "scoped", "--key", key, "--value", "v1")
		out := s.mustOK("envvar", "delete", "scoped", "--key", key)
		s.expectContains(out, "Deleted env var")
	})
	commandIt("envvar list scoped", func(s *compatSuite) {
		out := s.mustOK("envvar", "list", "scoped", "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("envvar export scoped", func(s *compatSuite) {
		out := s.mustOK("envvar", "export", "scoped")
		s.expectContainsAny(out, "#", "=")
	})
	commandIt("envvar import scoped", func(s *compatSuite) {
		key := s.envVarKey("SCOPED_IMPORT")
		file := s.writeFile("scoped.env", fmt.Sprintf("# scopeType: workspace\n%s=imported\n", key))
		out := s.mustOK("envvar", "import", "scoped", "-f", file)
		s.expectContains(out, "Import completed")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "scoped", "--key", key) })
	})
	commandIt("envvar create app", func(s *compatSuite) {
		key := s.envVarKey("APP_CREATE")
		out := s.mustOK("envvar", "create", "app", "--app", s.appID, "--key", key, "--value", "v1")
		s.expectContains(out, "Created")
		s.mustOK("envvar", "delete", "app", "--app", s.appID, "--key", key)
	})
	commandIt("envvar update app", func(s *compatSuite) {
		key := s.envVarKey("APP_UPDATE")
		s.mustOK("envvar", "create", "app", "--app", s.appID, "--key", key, "--value", "v1")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "app", "--app", s.appID, "--key", key) })
		out := s.mustOK("envvar", "update", "app", "--app", s.appID, "--key", key, "--value", "v2")
		s.expectContains(out, "Updated")
	})
	commandIt("envvar delete app", func(s *compatSuite) {
		key := s.envVarKey("APP_DELETE")
		s.mustOK("envvar", "create", "app", "--app", s.appID, "--key", key, "--value", "v1")
		out := s.mustOK("envvar", "delete", "app", "--app", s.appID, "--key", key)
		s.expectContains(out, "Deleted")
	})
	commandIt("envvar list app", func(s *compatSuite) {
		out := s.mustOK("envvar", "list", "app", "--app", s.appID, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("envvar export app", func(s *compatSuite) {
		s.mustOK("envvar", "export", "app", "--app", s.appID)
	})
	commandIt("envvar import app", func(s *compatSuite) {
		key := s.envVarKey("APP_IMPORT")
		file := s.writeFile("app.env", fmt.Sprintf("%s=imported\n", key))
		out := s.mustOK("envvar", "import", "app", "--app", s.appID, "-f", file)
		s.expectContains(out, "Import completed")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "app", "--app", s.appID, "--key", key) })
	})
	commandIt("envvar create env", func(s *compatSuite) {
		key := s.envVarKey("ENV_CREATE")
		out := s.mustOK("envvar", "create", "env", "--env", s.cfg.EnvName, "--key", key, "--value", "v1")
		s.expectContains(out, "Created")
		s.mustOK("envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key)
	})
	commandIt("envvar update env", func(s *compatSuite) {
		key := s.envVarKey("ENV_UPDATE")
		s.mustOK("envvar", "create", "env", "--env", s.cfg.EnvName, "--key", key, "--value", "v1")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key) })
		out := s.mustOK("envvar", "update", "env", "--env", s.cfg.EnvName, "--key", key, "--value", "v2")
		s.expectContains(out, "Updated")
	})
	commandIt("envvar delete env", func(s *compatSuite) {
		key := s.envVarKey("ENV_DELETE")
		s.mustOK("envvar", "create", "env", "--env", s.cfg.EnvName, "--key", key, "--value", "v1")
		out := s.mustOK("envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key)
		s.expectContains(out, "Deleted")
	})
	commandIt("envvar list env", func(s *compatSuite) {
		out := s.mustOK("envvar", "list", "env", "--env", s.cfg.EnvName, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("envvar export env", func(s *compatSuite) {
		s.mustOK("envvar", "export", "env", "--env", s.cfg.EnvName)
	})
	commandIt("envvar import env", func(s *compatSuite) {
		key := s.envVarKey("ENV_IMPORT")
		file := s.writeFile("env.env", fmt.Sprintf("%s=imported\n", key))
		out := s.mustOK("envvar", "import", "env", "--env", s.cfg.EnvName, "-f", file)
		s.expectContains(out, "Import completed")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key) })
	})

	// ---------- auth / version / update ----------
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
		// --check 只查询更新源，不安装；网络不可用时容忍失败，但不得是未知参数错误
		out, err := s.run("update", "--check")
		if err != nil {
			if strings.Contains(out, "unknown flag") || strings.Contains(out, "unknown shorthand flag") {
				s.fatalf("update --check flag incompatible:\n%s", out)
			}
			GinkgoWriter.Printf("update --check returned non-zero (tolerated): %v\n%s", err, out)
			return
		}
	})

	// ---------- workspace ----------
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
		s.expectContains(out, "[")
	})
	commandIt("workspace dashboard list", func(s *compatSuite) {
		out := s.mustOK("workspace", "dashboard", "list", "-o", "json")
		s.expectContains(out, "uid")
	})
})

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

// expectContains 断言输出包含子串。
func (s *compatSuite) expectContains(out, sub string) {
	ExpectWithOffset(1, out).To(ContainSubstring(sub))
}

// expectContainsAny 断言输出包含任一子串。
func (s *compatSuite) expectContainsAny(out string, subs ...string) {
	matched := false
	for _, sub := range subs {
		if strings.Contains(out, sub) {
			matched = true
			break
		}
	}
	ExpectWithOffset(1, matched).To(BeTrue(), "output contains none of %v:\n%s", subs, out)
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

// shortName 生成不超过 20 字符的短名称（环境/组件等字段有长度限制），
// 使用时间戳末 6 位 + 序号 + 调用方前缀保证唯一。
func (s *compatSuite) shortName(prefix string) string {
	appSeq++
	ts := s.unique
	if len(ts) > 6 {
		ts = ts[len(ts)-6:]
	}
	return fmt.Sprintf("%s%s%d", prefix, ts, appSeq)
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
