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

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

const (
	// maxProjectQueryConcurrency 并发向 BCS 查询项目下集群元数据（名称、网络配置）的上限。
	maxProjectQueryConcurrency = 8
	// maxClusterQueryConcurrency 并发查询各集群资源水位或命名空间用量的上限。
	maxClusterQueryConcurrency = 8
)

// loadClusterMetadata 仅集群列表和详情需要名称、网络配置。各项目只更新自己的绑定，避免共享集群相互覆盖。
func loadClusterMetadata(ctx context.Context, clusters []*clusterBinding) {
	groups := lo.GroupBy(clusters, func(c *clusterBinding) projectKey { return c.project })
	var g errgroup.Group
	g.SetLimit(maxProjectQueryConcurrency)
	for key, bindings := range groups {
		if key.tenantID == "" {
			continue // 归集时已记录租户缺失，无法选择查询项目所需的虚拟账号。
		}
		g.Go(func() error {
			// 切换到目标项目的租户，使下游 BCS 客户端解析该租户的平台虚拟账号并携带对应的 X-Bk-Tenant-Id。
			callCtx := tenant.WithTenantID(ctx, key.tenantID)
			records, err := listProjectClusters(callCtx, key.projectID)
			if err != nil {
				log.Warnf(callCtx, "list clusters of project %s: %v", key.projectID, err)
				for _, c := range bindings {
					c.metadataErr = err
				}
				return nil
			}
			byID := lo.KeyBy(records, func(c bcs.Cluster) string { return c.ID })
			for _, c := range bindings {
				record, ok := byID[c.meta.ClusterID]
				if !ok {
					c.metadataErr = errClusterMissingInBCS
					continue
				}
				c.name = lo.CoalesceOrEmpty(record.Name, c.meta.ClusterID)
				c.meta.NetworkSettings = record.NetworkSettings
			}
			return nil
		})
	}
	_ = g.Wait()
}

func listProjectClusters(ctx context.Context, id string) ([]bcs.Cluster, error) {
	if id == "" {
		return nil, nil
	}
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "init BCS client")
	}
	records, err := client.ListClustersByProject(ctx, id)
	return records, errors.Wrapf(err, "list project %s clusters", id)
}

// forEachCluster 每个任务只写当前集群的结果。没有有效身份时保留缺失标记，不使用管理员身份去查监控。
func forEachCluster(
	ctx context.Context,
	clusters []*clusterBinding,
	fn func(context.Context, *clusterBinding),
) {
	var g errgroup.Group
	g.SetLimit(maxClusterQueryConcurrency)
	for _, c := range clusters {
		if ctx.Err() != nil {
			break
		}
		// 所有关联空间均缺失或没有租户 ID 时，保留归集阶段的错误，
		// 跳过容量和命名空间查询，避免误用平台管理员所在租户的虚拟账号。
		if c.project.tenantID == "" {
			continue
		}
		g.Go(func() error {
			if ctx.Err() == nil {
				// 切换到目标集群所属租户，避免使用平台管理员所在租户的身份与请求头查询 BCS 监控。
				fn(tenant.WithTenantID(ctx, c.project.tenantID), c)
			}
			return nil
		})
	}
	_ = g.Wait()
}

func loadClusterCapacities(
	ctx context.Context, clusters []*clusterBinding,
) {
	forEachCluster(ctx, clusters, func(ctx context.Context, c *clusterBinding) {
		c.capacity, c.capacityErr = capacity.GetClusterCapacity(ctx, c.meta)
		if c.capacityErr != nil {
			log.Warnf(ctx, "get cluster %s capacity: %v", c.meta.ClusterID, c.capacityErr)
		}
	})
}

func loadNamespaceUsages(ctx context.Context, clusters []*clusterBinding) {
	forEachCluster(ctx, clusters, func(ctx context.Context, c *clusterBinding) {
		c.namespaces, c.namespaceErr = capacity.GetClusterNamespaceUsages(ctx, c.meta)
		if c.namespaceErr != nil {
			log.Warnf(ctx, "get cluster %s namespace usages: %v", c.meta.ClusterID, c.namespaceErr)
		}
	})
}
