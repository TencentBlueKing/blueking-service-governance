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

	. "github.com/onsi/ginkgo/v2"
)

var _ = Describe("envvar commands", func() {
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
		s.expectJSONArrayOrNull(out)
	})
	commandIt("envvar export scoped", func(s *compatSuite) {
		// 先创建一个可识别的变量，再断言导出内容确实包含该 key
		key := s.envVarKey("SCOPED_EXPORT")
		s.mustOK("envvar", "create", "scoped", "--key", key, "--value", "exported")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "scoped", "--key", key) })
		out := s.mustOK("envvar", "export", "scoped")
		s.expectContains(out, key+"=exported")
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
		s.expectJSONArrayOrNull(out)
	})
	commandIt("envvar export app", func(s *compatSuite) {
		key := s.envVarKey("APP_EXPORT")
		s.mustOK("envvar", "create", "app", "--app", s.appID, "--key", key, "--value", "exported")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "app", "--app", s.appID, "--key", key) })
		out := s.mustOK("envvar", "export", "app", "--app", s.appID)
		s.expectContains(out, key+"=exported")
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
		s.expectJSONArrayOrNull(out)
	})
	commandIt("envvar export env", func(s *compatSuite) {
		key := s.envVarKey("ENV_EXPORT")
		s.mustOK("envvar", "create", "env", "--env", s.cfg.EnvName, "--key", key, "--value", "exported")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key) })
		out := s.mustOK("envvar", "export", "env", "--env", s.cfg.EnvName)
		s.expectContains(out, key+"=exported")
	})
	commandIt("envvar import env", func(s *compatSuite) {
		key := s.envVarKey("ENV_IMPORT")
		file := s.writeFile("env.env", fmt.Sprintf("%s=imported\n", key))
		out := s.mustOK("envvar", "import", "env", "--env", s.cfg.EnvName, "-f", file)
		s.expectContains(out, "Import completed")
		DeferCleanup(func() { _, _ = s.rawRun(nil, "envvar", "delete", "env", "--env", s.cfg.EnvName, "--key", key) })
	})
})
