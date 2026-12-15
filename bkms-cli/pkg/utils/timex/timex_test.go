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

package timex_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/timex"
)

var _ = Describe("FormatAge", func() {
	It("formats sub-minute durations", func() {
		Expect(timex.FormatAge(30 * time.Second)).To(Equal("30s"))
	})

	It("formats minutes and seconds", func() {
		Expect(timex.FormatAge(2*time.Minute + 34*time.Second)).To(Equal("2m34s"))
		Expect(timex.FormatAge(5 * time.Minute)).To(Equal("5m"))
	})

	It("formats hours and minutes", func() {
		Expect(timex.FormatAge(time.Hour + 2*time.Minute)).To(Equal("1h2m"))
		Expect(timex.FormatAge(3 * time.Hour)).To(Equal("3h"))
	})

	It("formats days and hours", func() {
		Expect(timex.FormatAge(72*time.Hour + 4*time.Hour)).To(Equal("3d4h"))
		Expect(timex.FormatAge(24 * time.Hour)).To(Equal("1d"))
	})

	It("clamps negative durations to zero", func() {
		Expect(timex.FormatAge(-time.Minute)).To(Equal("0s"))
	})
})
