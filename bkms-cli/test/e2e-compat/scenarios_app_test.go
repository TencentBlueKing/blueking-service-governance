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
	"net"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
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
		s.expectJSONArrayOrNull(out)
	})
	commandIt("app build create", func(s *compatSuite) {
		id := s.createTempApp("compat-build-create")
		// 临时 App 为 imageRegistry 镜像源，服务端不支持对该来源触发 bkci 流水线构建。
		// 这是服务端对 imageRegistry 来源的明确契约（500 + unsupported source type），
		// 精确断言状态码与文案，其他错误（404 路由不存在、400 参数不兼容等）都判失败。
		s.expectAPIError(500,
			"unsupported source type to execute bkci pipeline build: imageRegistry",
			"app", "build", "create", "--app", id, "--branch", "main", "--image-tag", "compat-test")
	})
	commandIt("app component list", func(s *compatSuite) {
		out := s.mustOK("app", "component", "list", "--app", s.cfg.AppID, "-o", "json")
		s.expectJSONArrayOrNull(out)
	})
	commandIt("app component create", func(s *compatSuite) {
		id := s.createTempApp("compat-cmp-create")
		name := s.shortName("cmp")
		ref := s.firstWorkspaceComponentName()
		if ref == "" {
			// 测试空间下没有可引用的组件实例，属于环境前置条件缺失，显式跳过而非接受错误
			s.skipf("test environment precondition missing: workspace has no component instance to reference")
		}
		out := s.mustOK("app", "component", "create", "--app", id, "--ref", ref, "--name", name)
		s.expectContains(out, "referenced successfully")
	})
	commandIt("app component delete", func(s *compatSuite) {
		id := s.createTempApp("compat-cmp-delete")
		name := s.shortName("cmp")
		ref := s.firstWorkspaceComponentName()
		if ref == "" {
			s.skipf("test environment precondition missing: workspace has no component instance to reference")
		}
		s.mustOK("app", "component", "create", "--app", id, "--ref", ref, "--name", name)
		out := s.mustOK("app", "component", "delete", "--app", id, "--name", name)
		s.expectContains(out, "deleted successfully")
	})
	commandIt("app deploy list", func(s *compatSuite) {
		out := s.mustOK("app", "deploy", "list", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectJSONArrayOrNull(out)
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
		// 严格校验 precheck 接口仍可用：服务端必须返回 200 且响应是合法的预检查结果。
		// precheck 未通过（退出码 1）是业务结果，不算兼容性问题；
		// 但 404（旧接口被移除）等错误必须暴露为失败。
		out, err := s.run("app", "deploy", "precheck", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		if err != nil {
			s.expectContains(out, "precheck failed")
		}
		// 未通过时 JSON 之后还会追加错误行，只取其中的 JSON 对象做结构校验
		start, end := strings.Index(out, "{"), strings.LastIndex(out, "}")
		ExpectWithOffset(1, start >= 0 && end > start).To(BeTrue(), "expected JSON object in output:\n%s", out)
		obj := s.expectJSONObject(out[start : end+1])
		// 各版本输出字段不同：1.0.3~1.0.7 直接输出服务端返回的 undefinedVars / missingRequiredClusterAddons，
		// 之后的版本额外输出客户端推导的 passed。至少要有一组能证明服务端返回了预检查结果。
		_, hasPassed := obj["passed"]
		_, hasAddons := obj["missingRequiredClusterAddons"]
		ExpectWithOffset(1, obj).To(HaveKey("undefinedVars"))
		ExpectWithOffset(1, hasPassed || hasAddons).To(BeTrue(),
			"expected precheck result to contain passed or missingRequiredClusterAddons:\n%s", out)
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
		s.expectJSONArrayOrNull(out)
	})
	commandIt("app image refresh", func(s *compatSuite) {
		out := s.mustOK("app", "image", "refresh", "--app", s.cfg.AppID)
		// 服务端契约只允许两种成功结果：本次刷新完成，或已有刷新任务在进行中
		if strings.Contains(out, "already being refreshed") {
			s.expectContains(out, "Images of app")
			return
		}
		s.expectContains(out, "Refreshed images of app")
	})
	commandIt("app image promote", func(s *compatSuite) {
		// 不存在的 tag：严格断言服务端 404 与明确的 not found 文案
		out := s.expectAPIError(404, "not found",
			"app", "image", "promote", "--app", s.cfg.AppID, "--tag", "bkms-compat-not-exists")
		s.expectContains(out, "bkms-compat-not-exists")
	})
	commandIt("app instance list", func(s *compatSuite) {
		// 先创建部署记录，满足“已部署”前置条件后再断言实例列表返回成功
		id := s.createTempApp("compat-inst-list")
		s.mustOK("app", "deploy", "create", "--app", id, "--env", s.cfg.EnvName,
			"-f", s.writeFile("deploy.yaml", "replicas: 1\nimageTag: 202612181517\n"))
		out := s.mustOK("app", "instance", "list", "--app", id, "--env", s.cfg.EnvName, "-o", "json")
		s.expectJSONArrayOrNull(out)
	})
	commandIt("app instance delete", func(s *compatSuite) {
		id := s.createTempApp("compat-inst-delete")
		// 未部署的临时 App：服务端契约是 404 deploy record not found
		s.expectAPIError(404, "deploy record not found",
			"app", "instance", "delete", "--app", id, "--env", s.cfg.EnvName,
			"--instance-ids", "compat-bogus-instance", "--yes")
	})
	commandIt("app instance exec-admin-cmd", func(s *compatSuite) {
		// 临时 trpc App 无实例：服务端明确返回 400 且说明该 App 不可用 admin 命令
		s.expectAPIError(400, "tRPC admin commands are unavailable for this app",
			"app", "instance", "exec-admin-cmd", "--app", s.appID,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance", "--method", "GET", "--url", "/")
	})
	commandIt("app instance list-admin-cmds", func(s *compatSuite) {
		s.expectAPIError(400, "tRPC admin commands are unavailable for this app",
			"app", "instance", "list-admin-cmds", "--app", s.appID,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance")
	})
	commandIt("app instance polaris", func(s *compatSuite) {
		// 未部署的临时 App：服务端契约是 404 deploy record not found
		id := s.createTempApp("compat-inst-polaris")
		s.expectAPIError(404, "deploy record not found",
			"app", "instance", "polaris", "--app", id,
			"--env", s.cfg.EnvName, "--instance-ids", "compat-bogus-instance", "--weight", "100")
	})
	commandIt("app instance port-forward", func(s *compatSuite) {
		// 真实建立隧道：CLI 依次调用实例列表（预检实例 Running）、connect 接口（预检权限，CLI 只把 403 视为失败），
		// 本地有连接进来后才发起 WebSocket 隧道。因此必须对本地端口发起连接，才能覆盖服务端的
		// 白名单校验、连接目标 Pod 与 WebSocket 升级。
		instanceID := s.firstRunningInstance(s.cfg.AppID, s.cfg.EnvName)
		localPort := s.freeLocalPort()
		pf := s.startBackground("app", "instance", "port-forward",
			fmt.Sprintf("%d:%s", localPort, s.cfg.PFRemotePort),
			"--app", s.cfg.AppID, "--env", s.cfg.EnvName, "--instance", instanceID)
		pf.waitFor("forwarding established", time.Minute)

		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", localPort), 5*time.Second)
		ExpectWithOffset(1, err).NotTo(HaveOccurred(), "dial local port-forward listener:\n%s", pf.output())
		DeferCleanup(func() { _ = conn.Close() })

		// 隧道建立成功时 CLI 输出 "handling connection"；失败时输出 "port-forward connection failed" 及服务端错误
		Eventually(pf.output, 30*time.Second, 200*time.Millisecond).Should(
			Or(ContainSubstring("handling connection"), ContainSubstring("port-forward connection failed")))
		ExpectWithOffset(1, pf.output()).NotTo(ContainSubstring("port-forward connection failed"))
		ExpectWithOffset(1, pf.output()).To(ContainSubstring("handling connection"))
	})
	commandIt("app publish", func(s *compatSuite) {
		id := s.createTempApp("compat-publish")
		binFile := s.writeFile("publish-bin", "compat")
		// 先开启 dev-mode，使请求越过“未启用开发模式”的校验；
		// 临时 App 未部署，服务端契约是 404 no deployment record found for this environment。
		s.mustOK("app", "appspec", "dev-mode", "enable", "--app", id, "--env", s.cfg.EnvName)
		s.expectAPIError(404, "no deployment record found for this environment",
			"app", "publish", "--app", id, "--env", s.cfg.EnvName, "--all", "-f", binFile)
	})
	commandIt("app publish history", func(s *compatSuite) {
		// 严格校验 history 接口：必须返回成功且是合法的发布记录列表；
		// 旧版 CLI 若使用已移除的接口路径（404）应暴露为兼容性问题。
		out := s.mustOK("app", "publish", "history", "--app", s.cfg.AppID, "--env", s.cfg.EnvName, "-o", "json")
		s.expectJSONArrayOrNull(out)
	})
	commandIt("app publish restart", func(s *compatSuite) {
		id := s.createTempApp("compat-publish-restart")
		// 临时 App 未开启 dev-mode：服务端契约是 400 development mode is not enabled
		s.expectAPIError(400, "development mode is not enabled",
			"app", "publish", "restart", "--app", id, "--env", s.cfg.EnvName)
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
		s.expectJSONArrayOrNull(out)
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
	commandIt("app polaris list", func(s *compatSuite) {
		out := s.mustOK("app", "polaris", "list", "--app", s.appID, "-o", "json")
		s.expectJSONArrayOrNull(out)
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
		s.expectContains(w, "100")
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
