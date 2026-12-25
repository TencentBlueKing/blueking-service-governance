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

package crd_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status/custom/crd"
)

var _ = Describe("CRD Parse", func() {
	makeCondManifest := func(conds ...map[string]any) map[string]any {
		list := make([]any, len(conds))
		for i, c := range conds {
			list[i] = c
		}
		return map[string]any{"status": map[string]any{"conditions": list}}
	}

	DescribeTable("condition resolution",
		func(manifest map[string]any, expectedCode string) {
			Expect(crd.Parse(manifest).Code).To(Equal(expectedCode))
		},
		Entry("nil manifest -> Unknown", nil, k8sstatus.Unknown),
		Entry("no conditions yet -> Healthy", map[string]any{}, k8sstatus.Healthy),
		Entry("established -> Healthy", makeCondManifest(
			map[string]any{"type": "NamesAccepted", "status": "True"},
			map[string]any{"type": "Established", "status": "True"},
		), k8sstatus.Healthy),
		Entry("name conflict -> Degraded", makeCondManifest(
			map[string]any{"type": "NamesAccepted", "status": "False"},
		), k8sstatus.Degraded),
		Entry("not established yet -> Progressing", makeCondManifest(
			map[string]any{"type": "NamesAccepted", "status": "True"},
			map[string]any{"type": "Established", "status": "False"},
		), k8sstatus.Progressing),
	)
})
