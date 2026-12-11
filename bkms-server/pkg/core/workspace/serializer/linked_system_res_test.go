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

package serializer_test

import (
	"encoding/json"

	"github.com/gin-gonic/gin/binding"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
)

var _ = Describe("Linked resource serializer", func() {
	DescribeTable("DisableWorkspaceLinkedSystemResInput validation",
		func(systems []statechange.BkSystem, valid bool) {
			err := binding.Validator.ValidateStruct(serializer.DisableWorkspaceLinkedSystemResInput{
				LinkedSystemRes: systems,
			})
			Expect(err == nil).To(Equal(valid))
		},
		Entry("bkci and bkmonitor", []statechange.BkSystem{"bkci", "bkmonitor"}, true),
		Entry("empty", []statechange.BkSystem{}, false),
		Entry("bcs is not supported", []statechange.BkSystem{"bcs"}, false),
		Entry("duplicated", []statechange.BkSystem{"bkci", "bkci"}, false),
	)

	DescribeTable("SetWorkspaceStateInput validation",
		func(systems []statechange.BkSystem, valid bool) {
			err := binding.Validator.ValidateStruct(serializer.SetWorkspaceStateInput{
				State: "Disabled", LinkedSystemRes: systems,
			})
			Expect(err == nil).To(Equal(valid))
		},
		Entry("without linked resources", nil, true),
		Entry("with bkmonitor", []statechange.BkSystem{"bkmonitor"}, true),
		Entry("with unknown system", []statechange.BkSystem{"bcs"}, false),
	)

	It("outputs blocked as null for operable resources and as an object otherwise", func() {
		output := serializer.NewLinkedSystemResOutputObjs([]statechange.LinkedSystemRes{
			{System: statechange.BkSystemBKCI, ID: "game-ops", Blocked: &statechange.LinkedSystemResBlock{
				Reason: statechange.LinkedSystemResInUse,
				UsedBy: []statechange.WorkspaceRef{{ID: "mobile-ops", DisplayName: "移动端运营"}},
			}},
			{System: statechange.BkSystemBKMonitor, ID: "-100001"},
			{System: statechange.BkSystemBCS, ID: "game-ops", Blocked: &statechange.LinkedSystemResBlock{
				Reason: statechange.LinkedSystemResUnsupported,
			}},
		})

		raw, err := json.Marshal(lo.Map(output, func(o serializer.LinkedSystemResOutputObj, _ int) any {
			return o.Blocked
		}))
		Expect(err).NotTo(HaveOccurred())
		Expect(raw).To(MatchJSON(`[
			{"reason": "inUse", "usedByWorkspaces": [{"id": "mobile-ops", "displayName": "移动端运营"}]},
			null,
			{"reason": "unsupported", "usedByWorkspaces": []}
		]`))
	})
})
