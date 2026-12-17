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

package runtime

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SortTagsNaturalDesc", func() {
	DescribeTable(
		"sorts tags in natural descending order",
		func(in, want []string) { Expect(SortTagsNaturalDesc(in)).To(Equal(want)) },
		Entry(
			"semver",
			[]string{"3.9.1-slim", "3.10.22-slim", "3.15.2-slim"},
			[]string{"3.15.2-slim", "3.10.22-slim", "3.9.1-slim"},
		),
		Entry(
			"dates",
			[]string{"20260901", "20261123", "2026-9-2", "2026-11-23"},
			[]string{"20261123", "20260901", "2026-11-23", "2026-9-2"},
		),
		Entry(
			"variants",
			[]string{"1.26.4", "1.26.5", "1.26.4-alpine3.24", "1.26.5-alpine3.24"},
			[]string{"1.26.5-alpine3.24", "1.26.5", "1.26.4-alpine3.24", "1.26.4"},
		),
		Entry(
			"text after numeric",
			[]string{"latest", "stable", "3.10.0-slim", "3.12.1-slim"},
			[]string{"3.12.1-slim", "3.10.0-slim", "stable", "latest"},
		),
		Entry(
			"no overflow",
			[]string{"202611240000000000000001", "202611240000000000000010"},
			[]string{"202611240000000000000010", "202611240000000000000001"},
		),
		Entry(
			"compares following segments before breaking ties on leading zeros",
			[]string{"1.9", "01.10", "1.09", "1.9-slim"},
			[]string{"01.10", "1.9-slim", "1.9", "1.09"},
		),
	)
})
