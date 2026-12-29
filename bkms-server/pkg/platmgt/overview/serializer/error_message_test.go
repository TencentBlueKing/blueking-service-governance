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

package serializer

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview"
)

var _ = Describe("Cluster error formatting", func() {
	It("formats localized messages and deduplicates combined errors", func() {
		zh := i18n.WithLang(context.Background(), i18n.LangZH)

		ws := NewWorkspaceResourceUsageOutput(zh, overview.WorkspaceResourceUsage{
			ID: "ws-1",
			FailedClusters: []overview.FailedCluster{
				{
					ClusterID: "BCS-K8S-001",
					Errors: overview.ClusterErrors{
						CapacityErr: &capacity.MetricError{
							Name: capacity.MetricClusterOverview,
							Err:  context.DeadlineExceeded,
						},
						NamespaceErr: &capacity.MetricError{
							Name: capacity.MetricPodStatusPhase,
							Err:  &bcs.MonitorError{StatusCode: 403, Detail: "private upstream detail"},
						},
					},
				},
			},
		})
		Expect(ws.FailedClusters).To(Equal([]FailedClusterOutput{
			{ClusterID: "BCS-K8S-001", Reason: "查询集群资源指标超时; 无权限查询命名空间实例数"},
		}))
	})

	It("reports missing tenant and unavailable Service IP capacity", func() {
		zh := i18n.WithLang(context.Background(), i18n.LangZH)

		missingTenant := NewClusterCapacityOutput(zh, overview.ClusterCapacityItem{
			ClusterID: "BCS-K8S-001",
			Errors:    overview.ClusterErrors{MetadataErr: overview.ErrClusterTenantNotFound},
		})
		Expect(missingTenant.ErrorMessage).To(Equal("无法从集群关联的空间确定查询所需的租户"))

		missingProject := NewClusterCapacityOutput(zh, overview.ClusterCapacityItem{
			ClusterID: "BCS-K8S-003",
			Errors:    overview.ClusterErrors{MetadataErr: overview.ErrClusterProjectNotFound},
		})
		Expect(missingProject.ErrorMessage).To(Equal("集群关联的空间未绑定 BCS 项目"))

		missingAccount := NewClusterCapacityOutput(zh, overview.ClusterCapacityItem{
			ClusterID: "BCS-K8S-004",
			Errors:    overview.ClusterErrors{CapacityErr: overview.ErrClusterAccountNotFound},
		})
		Expect(missingAccount.ErrorMessage).To(Equal("集群所属租户未配置平台虚拟账号"))

		noServiceIP := NewClusterCapacityOutput(zh, overview.ClusterCapacityItem{
			ClusterID: "BCS-K8S-002",
		})
		Expect(noServiceIP.ErrorMessage).To(Equal("无法获取 Service IP 上限"))
	})
})
