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

package overview

import (
	"context"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("Cluster bindings", func() {
	It("deduplicates namespace usage within each workspace and across the platform", func() {
		workspaces := []workspace.Workspace{{ID: "a"}, {ID: "b"}, {ID: "empty"}}
		shared := envmodel.BizCluster{ClusterID: "shared", Namespace: "demo"}
		envs := []envmodel.Environment{
			{WorkspaceID: "a", Cluster: shared},
			{WorkspaceID: "a", Cluster: shared},
			{WorkspaceID: "b", Cluster: shared},
		}
		clusters := []*clusterBinding{{
			meta: capacity.ClusterMeta{ClusterID: "shared"},
			namespaces: map[string]capacity.NamespaceUsage{
				"demo": {InstanceCount: 3, RunningInstanceCount: 2, AbnormalInstanceCount: 1, CPURequestCores: 1.5},
			},
		}}
		list := aggregateWorkspaceUsages(workspaces, envs, clusters, nil)
		Expect(list.Statistics).To(Equal(InstanceStatistics{
			InstanceCount: 3, RunningInstanceCount: 2, AbnormalInstanceCount: 1,
		}))
		Expect(list.Results).To(HaveLen(3))
		Expect(list.Results[0].EnvCount).To(Equal(2))
		Expect(list.Results[0].CPURequestCores).To(Equal(1.5))
		Expect(list.Results[1].InstanceCount).To(Equal(3))
		Expect(list.Results[2].InstanceCount).To(BeZero())
	})

	It("keeps the selected project's metadata for shared clusters", func() {
		mockey.PatchConvey("project-scoped lookup", GinkgoT(), func() {
			envs := []envmodel.Environment{
				{WorkspaceID: "missing", Cluster: envmodel.BizCluster{ClusterID: "shared", ProjectCode: "stale"}},
				{WorkspaceID: "a", Cluster: envmodel.BizCluster{ClusterID: "shared", ProjectCode: "stale"}},
				{WorkspaceID: "b", Cluster: envmodel.BizCluster{ClusterID: "shared"}},
				{WorkspaceID: "b", Cluster: envmodel.BizCluster{ClusterID: "other"}},
			}
			clusters := collectBoundClusters(context.Background(), envs, []workspace.Workspace{
				{
					ID:        "a",
					TenantID:  "ta",
					BkSystems: workspace.BkSystems{BkBCSProjectID: "pa", BkBCSProjectCode: "code-a"},
				},
				{
					ID:        "b",
					TenantID:  "tb",
					BkSystems: workspace.BkSystems{BkBCSProjectID: "pb", BkBCSProjectCode: "code-b"},
				},
			})
			fake := &fakeBCSClient{clustersByProject: map[string][]bcs.Cluster{
				"pa": {{ID: "shared", Name: "A"}, {ID: "other", Name: "wrong"}},
				"pb": {{ID: "shared", Name: "wrong"}, {ID: "other", Name: "B"}},
			}}
			mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
			mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
			loadClusterMetadata(context.Background(), clusters)
			Expect(clusters).To(HaveLen(2))
			Expect(clusters[0].name).To(Equal("B"))
			Expect(clusters[1].name).To(Equal("A"))
			Expect(clusters[1].project).To(Equal(projectKey{tenantID: "ta", projectID: "pa"}))
			Expect(clusters[1].meta.ProjectCode).To(Equal("code-a"))
			Expect(clusters[1].envs).To(HaveLen(3))
			item := clusters[1].toCapacityItem()
			Expect(item.TenantIDs).To(Equal([]string{"ta", "tb"}))
			Expect(item.Envs[0].TenantID).To(BeEmpty())
			Expect(item.Envs[1].TenantID).To(Equal("ta"))
			Expect(item.Envs[2].TenantID).To(Equal("tb"))
		})
	})

	It("skips missing tenants rather than falling back to the caller", func() {
		ctx := tenant.WithTenantID(context.Background(), "admin")
		clusters := collectBoundClusters(ctx, []envmodel.Environment{
			{WorkspaceID: "missing", Cluster: envmodel.BizCluster{ClusterID: "shared", ProjectCode: "p"}},
		}, nil)
		loadClusterMetadata(ctx, clusters)
		loadClusterCapacities(ctx, clusters)
		loadNamespaceUsages(ctx, clusters)
		Expect(clusters[0].toCapacityItem().Errors.MetadataErr).To(MatchError(ErrClusterTenantNotFound))
		Expect(clusters[0].toCapacityItem().TenantIDs).To(Equal([]string{}))
		Expect(clusters[0].errors().HasError()).To(BeTrue())
	})

	It("marks usage incomplete when the bound workspace has no tenant ID", func() {
		workspaces := []workspace.Workspace{{ID: "a"}}
		envs := []envmodel.Environment{
			{WorkspaceID: "a", Cluster: envmodel.BizCluster{ClusterID: "shared", Namespace: "demo"}},
		}
		clusters := collectBoundClusters(context.Background(), envs, workspaces)
		list := aggregateWorkspaceUsages(workspaces, envs, clusters, nil)
		Expect(list.Statistics.Incomplete).To(BeTrue())
		Expect(list.Results[0].FailedClusters).To(HaveLen(1))
		Expect(list.Results[0].FailedClusters[0].Errors.MetadataErr).To(MatchError(ErrClusterTenantNotFound))
	})

	It("marks clusters missing in BCS with internal metadata error instead of ErrClusterNotFound", func() {
		mockey.PatchConvey("missing in bcs project", GinkgoT(), func() {
			envs := []envmodel.Environment{
				{WorkspaceID: "a", Cluster: envmodel.BizCluster{ClusterID: "missing-in-bcs"}},
			}
			clusters := collectBoundClusters(context.Background(), envs, []workspace.Workspace{
				{
					ID:        "a",
					TenantID:  "ta",
					BkSystems: workspace.BkSystems{BkBCSProjectID: "pa", BkBCSProjectCode: "code-a"},
				},
			})
			fake := &fakeBCSClient{clustersByProject: map[string][]bcs.Cluster{"pa": {}}}
			mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
			mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
			loadClusterMetadata(context.Background(), clusters)
			Expect(clusters[0].metadataErr).To(MatchError(errClusterMissingInBCS))
			Expect(clusters[0].metadataErr).NotTo(MatchError(ErrClusterNotFound))
		})
	})

	It("counts a shared namespace once per physical cluster", func() {
		seen := make(namespaceSet)
		Expect(seen.add("a", "ns")).To(BeTrue())
		Expect(seen.add("a", "ns")).To(BeFalse())
		Expect(seen.add("b", "ns")).To(BeTrue())
		Expect(seen.add("", "ns")).To(BeFalse())
		Expect(seen.add("a", "")).To(BeFalse())
	})
})
