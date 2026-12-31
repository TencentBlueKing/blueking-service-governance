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

package generic_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status/generic"
)

var _ = Describe("Generic Parse", func() {
	makeCondManifest := func(conds ...map[string]any) map[string]any {
		list := make([]any, len(conds))
		for i, c := range conds {
			list[i] = c
		}
		return map[string]any{"status": map[string]any{"conditions": list}}
	}

	DescribeTable(
		"generic resource status resolution",
		func(manifest map[string]any, expectedCode string) {
			Expect(generic.Parse(manifest).Code).To(Equal(expectedCode))
		},
		Entry("nil manifest -> Unknown", nil, k8sstatus.Unknown),
		Entry("declarative resource without status -> Healthy", map[string]any{}, k8sstatus.Healthy),
		Entry("Available=True with Progressing=True -> Healthy", makeCondManifest(
			map[string]any{"type": "Available", "status": "True"},
			map[string]any{"type": "Progressing", "status": "True"},
		), k8sstatus.Healthy),
		Entry("Accepted=True does not override Ready=Unknown", makeCondManifest(
			map[string]any{"type": "Accepted", "status": "True"},
			map[string]any{"type": "Ready", "status": "Unknown"},
		), k8sstatus.Unknown),
		Entry("Programmed=Unknown before Accepted=True -> Unknown", makeCondManifest(
			map[string]any{"type": "Programmed", "status": "Unknown"},
			map[string]any{"type": "Accepted", "status": "True"},
		), k8sstatus.Unknown),
		Entry("unknown readiness while progressing -> Progressing", makeCondManifest(
			map[string]any{"type": "Accepted", "status": "True"},
			map[string]any{"type": "Ready", "status": "Unknown"},
			map[string]any{"type": "Progressing", "status": "True"},
		), k8sstatus.Progressing),
		Entry("Ready=False while Reconciling=True -> Progressing", makeCondManifest(
			map[string]any{"type": "Ready", "status": "False"},
			map[string]any{"type": "Reconciling", "status": "True"},
		), k8sstatus.Progressing),
		Entry("Degraded takes priority over lagging gen", map[string]any{
			"metadata": map[string]any{"generation": int64(5)},
			"status": map[string]any{
				"observedGeneration": int64(3),
				"conditions":         []any{map[string]any{"type": "Degraded", "status": "True"}},
			},
		}, k8sstatus.Degraded),
		Entry("stale condition observedGeneration -> Progressing", map[string]any{
			"metadata": map[string]any{"generation": int64(12)},
			"status": map[string]any{
				"conditions": []any{
					map[string]any{"type": "Ready", "status": "True", "observedGeneration": int64(9)},
				},
			},
		}, k8sstatus.Progressing),
		Entry("terminating -> Progressing", map[string]any{
			"metadata": map[string]any{"deletionTimestamp": "2026-12-24T10:00:00Z"},
		}, k8sstatus.Progressing),
		Entry("phase Pending -> Progressing", map[string]any{
			"status": map[string]any{"phase": "Pending"},
		}, k8sstatus.Progressing),
		Entry("phase Bound -> Healthy", map[string]any{
			"status": map[string]any{"phase": "Bound"},
		}, k8sstatus.Healthy),
		Entry("phase Failed -> Degraded", map[string]any{
			"status": map[string]any{"phase": "Failed"},
		}, k8sstatus.Degraded),
		Entry("unrecognized phase -> Unknown", map[string]any{
			"status": map[string]any{"phase": "Custom"},
		}, k8sstatus.Unknown),
		Entry("non-standard status -> Unknown", map[string]any{
			"status": map[string]any{"customState": "x"},
		}, k8sstatus.Unknown),
		Entry("non-map status -> Unknown", map[string]any{
			"status": "Failed",
		}, k8sstatus.Unknown),
	)

	DescribeTable("phase fallback with unknown readiness", func(phase, expectedCode string) {
		manifest := makeCondManifest(map[string]any{"type": "Ready", "status": "Unknown"})
		manifest["status"].(map[string]any)["phase"] = phase
		Expect(generic.Parse(manifest).Code).To(Equal(expectedCode))
	},
		Entry("Running does not imply readiness", "Running", k8sstatus.Unknown),
		Entry("Failed still indicates failure", "Failed", k8sstatus.Degraded),
		Entry("Pending still indicates progress", "Pending", k8sstatus.Progressing),
	)
})
