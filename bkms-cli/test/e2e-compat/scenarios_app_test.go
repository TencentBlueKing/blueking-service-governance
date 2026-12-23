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
	"strings"

	. "github.com/onsi/ginkgo/v2"
)

var _ = Describe("app commands", func() {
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
		ref := s.firstWorkspaceComponentName()
		if ref == "" {
			// 工作空间下没有可引用的组件实例：服务端返回 404 component not found，接受该服务端响应
			s.acceptAPIError("app", "component", "create", "--app", id, "--ref", "abc", "--name", name)
			return
		}
		out := s.mustOK("app", "component", "create", "--app", id, "--ref", ref, "--name", name)
		s.expectContains(out, "referenced successfully")
	})
	commandIt("app component delete", func(s *compatSuite) {
		id := s.createTempApp("compat-cmp-delete")
		name := s.shortName("cmp")
		ref := s.firstWorkspaceComponentName()
		if ref == "" {
			// 工作空间下没有可引用的组件实例：接受服务端业务错误响应
			s.acceptAPIError("app", "component", "delete", "--app", id, "--name", name)
			return
		}
		s.mustOK("app", "component", "create", "--app", id, "--ref", ref, "--name", name)
		out := s.mustOK("app", "component", "delete", "--app", id, "--name", name)
		s.expectContains(out, "deleted successfully")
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
		// 共享 App 可能尚未有镜像（输出 []），只要求是合法列表响应
		s.expectContainsAny(out, "repository", "[")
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
		// 共享 App 在目标环境可能尚未部署：服务端返回 404 deploy record not found，接受该服务端响应
		out := s.acceptAPIError("app", "instance", "list", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectContainsAny(out, "[", "deploy record not found", "[404]", "not found")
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
	commandIt("app dashboard list", func(s *compatSuite) {
		out := s.mustOK("app", "dashboard", "list", "--app", s.appID, "-o", "json")
		s.expectContains(out, "[")
	})
	commandIt("app dashboard create", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-create")
		uid := s.firstDashboardUID()
		if uid == "" {
			// 空间监控项目未就绪（BkMonitorProjectID 为空）：接受服务端业务错误
			s.acceptAPIError("app", "dashboard", "create", "--app", id, "--uid", "compat-no-dashboard")
			return
		}
		out := s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		s.expectContains(out, "bound successfully")
		s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
	})
	commandIt("app dashboard update", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-update")
		uid := s.firstDashboardUID()
		if uid == "" {
			// 空间监控项目未就绪（BkMonitorProjectID 为空）：接受服务端业务错误
			s.acceptAPIError("app", "dashboard", "update", "--app", id,
				"--uid", "compat-no-dashboard", "--new-uid", "compat-no-dashboard-2")
			return
		}
		s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		out := s.mustOK("app", "dashboard", "update", "--app", id, "--uid", uid, "--new-uid", uid)
		s.expectContains(out, "updated successfully")
		s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
	})
	commandIt("app dashboard delete", func(s *compatSuite) {
		id := s.createTempApp("compat-dash-delete")
		uid := s.firstDashboardUID()
		if uid == "" {
			// 空间监控项目未就绪（BkMonitorProjectID 为空）：接受服务端业务错误
			s.acceptAPIError("app", "dashboard", "delete", "--app", id, "--uid", "compat-no-dashboard")
			return
		}
		s.mustOK("app", "dashboard", "create", "--app", id, "--uid", uid)
		out := s.mustOK("app", "dashboard", "delete", "--app", id, "--uid", uid)
		s.expectContains(out, "unbound successfully")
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
})
