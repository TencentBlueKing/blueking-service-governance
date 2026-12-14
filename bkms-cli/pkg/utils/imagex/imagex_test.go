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

package imagex_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/imagex"
)

var _ = Describe("Tag", func() {
	DescribeTable("extracts the tag from image references",
		func(input, expected string) {
			Expect(imagex.Tag(input)).To(Equal(expected))
		},
		Entry("tag only", "v1.2.3", "v1.2.3"),
		Entry("full image", "mirrors.example.com/ns/app:v1.2.3", "v1.2.3"),
		Entry("registry with port and tag", "registry:5000/ns/app:v1.2.3", "v1.2.3"),
		Entry("registry with port and no tag", "registry:5000/ns/app", "registry:5000/ns/app"),
		Entry("trims whitespace", "  repo/app:v2  ", "v2"),
		Entry("empty value", "", ""),
	)
})
