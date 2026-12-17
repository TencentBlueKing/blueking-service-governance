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

package metrics

import (
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/boundedset"
)

var _ = Describe("normalizeCLIVersionWithSet", func() {
	It("preserves sentinel values without consuming bounded set capacity", func() {
		labels := boundedset.New[string](2)

		Expect(normalizeCLIVersionWithSet("", labels)).To(Equal(""))
		Expect(normalizeCLIVersionWithSet("dev", labels)).To(Equal("dev"))
		Expect(normalizeCLIVersionWithSet("invalid", labels)).To(Equal("invalid"))
		Expect(normalizeCLIVersionWithSet("<1.0.3", labels)).To(Equal("<1.0.3"))
		Expect(normalizeCLIVersionWithSet("not-a-semver", labels)).To(Equal("invalid"))
		Expect(labels.Len()).To(Equal(0))
	})

	It("folds prerelease/build suffixes and bounds distinct semver labels to cap plus overflow", func() {
		const capLimit = 5
		labels := boundedset.New[string](capLimit)

		// 相同 core version 的 prerelease/build 应共享同一槽位
		Expect(normalizeCLIVersionWithSet("1.0.7-alpha.1+build1", labels)).To(Equal("1.0.7"))
		Expect(normalizeCLIVersionWithSet("1.0.7-rc.2+build2", labels)).To(Equal("1.0.7"))
		Expect(labels.Len()).To(Equal(1))

		// 填满剩余槽位，并持续发送大量不同合法 semver，超出部分应全部归入 other
		distinctOutputs := map[string]struct{}{"1.0.7": {}}
		for i := range 200 {
			out := normalizeCLIVersionWithSet(fmt.Sprintf("1.0.%d", 1000+i), labels)
			distinctOutputs[out] = struct{}{}
		}

		Expect(labels.Len()).To(Equal(capLimit))
		Expect(distinctOutputs).To(HaveLen(capLimit + 1))
		Expect(distinctOutputs).To(HaveKey(cliVersionMetricOverflow))

		// 已接纳的版本继续原样返回，新版本稳定归入 other
		Expect(normalizeCLIVersionWithSet("1.0.7", labels)).To(Equal("1.0.7"))
		Expect(normalizeCLIVersionWithSet("1.0.1000", labels)).To(Equal("1.0.1000"))
		Expect(normalizeCLIVersionWithSet("9.9.9", labels)).To(Equal(cliVersionMetricOverflow))
	})

	It("uses the default cap of 1024 for the global CLI version label set", func() {
		Expect(cliVersionMetricLabels.Cap()).To(Equal(maxCLIVersionMetricLabels))
		Expect(maxCLIVersionMetricLabels).To(Equal(1024))
	})
})
