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
)

var _ = Describe("env commands", func() {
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
})
