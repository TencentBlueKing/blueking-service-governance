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

package registry

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ImageRegistry.ContainsImage", func() {
	const registryAddr = "docker.bkrepo.example.com/demo/repo"

	DescribeTable("path boundary",
		func(registry, imageName string, expected bool) {
			Expect((&ImageRegistry{Registry: registry}).ContainsImage(imageName)).To(Equal(expected))
		},
		Entry("matches a repository under the registry path",
			registryAddr, "docker.bkrepo.example.com/demo/repo/my-golang", true),
		Entry("matches a nested repository under the registry path",
			registryAddr, "docker.bkrepo.example.com/demo/repo/team/my-golang", true),
		Entry("does not match a sibling path that only shares a prefix substring",
			registryAddr, "docker.bkrepo.example.com/demo/repo-evil/my-golang", false),
		Entry("does not match the registry address itself without a repository name",
			registryAddr, "docker.bkrepo.example.com/demo/repo", false),
		Entry("does not match an official image name",
			registryAddr, "golang", false),
		Entry("does not match a blank image name",
			registryAddr, "", false),
		Entry("matches regardless of registry host letter case",
			registryAddr, "DOCKER.BKRepo.example.com/demo/repo/my-golang", true),
		Entry("matches localhost without a port",
			"localhost/team", "localhost/team/app", true),
		Entry("does not match a sibling localhost path",
			"localhost/team", "localhost/team-other/app", false),
		Entry("does not treat a short name as an explicit registry",
			"team/repo", "team/repo/app", false),
	)

	DescribeTable("normalizes the registry address",
		func(addr string) {
			Expect((&ImageRegistry{Registry: addr}).ContainsImage(registryAddr + "/my-golang")).To(BeTrue())
		},
		Entry("trailing slash", registryAddr+"/"),
		Entry("https", "https://"+registryAddr),
		Entry("http", "http://"+registryAddr),
		Entry("mixed case https", "HTTPS://DOCKER.BKRepo.example.com/demo/repo"),
	)
})
