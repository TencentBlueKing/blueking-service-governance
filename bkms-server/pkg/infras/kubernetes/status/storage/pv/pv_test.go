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

package pv_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status/storage/pv"
)

var _ = Describe("PV Parse", func() {
	DescribeTable(
		"phase resolution",
		func(manifest map[string]any, expectedCode string) {
			Expect(pv.Parse(manifest).Code).To(Equal(expectedCode))
		},
		Entry("nil manifest -> Unknown", nil, k8sstatus.Unknown),
		Entry(
			"Available -> Healthy",
			map[string]any{"status": map[string]any{"phase": "Available"}},
			k8sstatus.Healthy,
		),
		Entry("Bound -> Healthy", map[string]any{"status": map[string]any{"phase": "Bound"}}, k8sstatus.Healthy),
		Entry(
			"Released -> Progressing",
			map[string]any{"status": map[string]any{"phase": "Released"}},
			k8sstatus.Progressing,
		),
		Entry("Failed -> Degraded", map[string]any{"status": map[string]any{"phase": "Failed"}}, k8sstatus.Degraded),
		Entry("empty -> Unknown", map[string]any{}, k8sstatus.Unknown),
	)
})
