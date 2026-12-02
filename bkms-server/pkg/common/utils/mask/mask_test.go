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

package mask_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/mask"
)

var _ = Describe("String", func() {
	DescribeTable("should mask a string",
		func(s string, keep int, want string) {
			Expect(mask.String(s, keep)).To(Equal(want))
		},
		Entry("keeps both ends when long enough", "bkt-aaaaaaaaaaaaaaaa1111", 4, "bkt-****1111"),
		Entry("keeps only the tail when shorter", "bkt-1111", 4, "****1111"),
		Entry("uses character length consistently for unicode strings", "北1", 1, "****1"),
		Entry("masks everything when no longer than keep", "bkt", 4, "****"),
		Entry("masks everything when keep is not positive", "bkt-1111", 0, "****"),
	)
})
