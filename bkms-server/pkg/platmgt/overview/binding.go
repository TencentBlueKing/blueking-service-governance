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
	"cmp"
	"context"
	"slices"

	"github.com/samber/lo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
)

type projectKey struct {
	tenantID  string
	projectID string
}

// clusterBinding 绑定关系、查询身份及结果按物理集群归集，避免依赖多个切片的顺序。
type clusterBinding struct {
	project      projectKey
	meta         capacity.ClusterMeta
	name         string
	envs         []ClusterBoundEnv
	capacity     *capacity.ClusterCapacity
	namespaces   map[string]capacity.NamespaceUsage
	capacityErr  error
	namespaceErr error
	metadataErr  error
}

type clusterNamespaceKey struct {
	clusterID string
	namespace string
}

type namespaceSet map[clusterNamespaceKey]struct{}

// add 只在首次遇到有效绑定时返回 true。同一集群的命名空间仅在空间内由特性环境共享。
func (seen namespaceSet) add(clusterID, namespace string) bool {
	if clusterID == "" || namespace == "" {
		return false
	}
	key := clusterNamespaceKey{clusterID: clusterID, namespace: namespace}
	if _, exists := seen[key]; exists {
		return false
	}
	seen[key] = struct{}{}
	return true
}

func (c *clusterBinding) errors() ClusterErrors {
	return ClusterErrors{
		MetadataErr:  c.metadataErr,
		CapacityErr:  c.capacityErr,
		NamespaceErr: c.namespaceErr,
	}
}

func (c *clusterBinding) toCapacityItem() ClusterCapacityItem {
	m := c.capacity
	if m == nil {
		m = &capacity.ClusterCapacity{}
	}

	// 共享集群关联的租户来自所有绑定环境，不能只取调用 BCS 时选用的租户。
	tenantIDs := lo.FilterMap(c.envs, func(env ClusterBoundEnv, _ int) (string, bool) {
		return env.TenantID, env.TenantID != ""
	})
	slices.Sort(tenantIDs)
	return ClusterCapacityItem{
		TenantIDs:   slices.Compact(tenantIDs),
		Errors:      c.errors(),
		ClusterID:   c.meta.ClusterID,
		ClusterName: c.name,
		ProjectCode: c.meta.ProjectCode,
		CPU:         m.CPU,
		Memory:      m.Memory,
		ServiceIP:   m.ServiceIP,
		UpdatedAt:   m.UpdatedAt,
		Envs:        c.envs,
	}
}

// collectBoundClusters 按物理集群归集环境，共享集群选用首个租户 ID 非空的空间查询 BCS。
func collectBoundClusters(
	ctx context.Context, envs []envmodel.Environment, workspaces []bkmsworkspace.Workspace,
) []*clusterBinding {
	wsByID := lo.KeyBy(workspaces, func(ws bkmsworkspace.Workspace) string { return ws.ID })
	byID := make(map[string]*clusterBinding)
	for i := range envs {
		e := &envs[i]
		id := e.Cluster.ClusterID
		if id == "" {
			continue
		}
		c := byID[id]
		if c == nil {
			c = &clusterBinding{meta: capacity.ClusterMeta{ClusterID: id}, name: id}
			byID[id] = c
		}
		ws := wsByID[e.WorkspaceID]
		if ws.TenantID != "" && c.project.tenantID == "" {
			c.project = projectKey{tenantID: ws.TenantID, projectID: ws.BkSystems.BkBCSProjectID}
			c.meta.ProjectCode = ws.BkSystems.BkBCSProjectCode
		}
		c.envs = append(c.envs, ClusterBoundEnv{
			TenantID:       ws.TenantID,
			WorkspaceID:    e.WorkspaceID,
			WorkspaceName:  ws.DisplayName,
			EnvID:          e.ID.Hex(),
			EnvName:        e.Name,
			EnvDisplayName: e.DisplayName,
			Type:           e.Type,
		})
	}
	clusters := lo.Values(byID)
	for _, c := range clusters {
		// 环境和空间分两次读取，空间可能已被删除，也可能是历史数据缺少租户 ID。
		// 等所有绑定归集完成再判断，避免共享集群还有可用空间时误报。
		if c.project.tenantID == "" {
			c.metadataErr = ErrClusterTenantNotFound
			workspaceIDs := lo.Uniq(lo.Map(c.envs, func(e ClusterBoundEnv, _ int) string { return e.WorkspaceID }))
			log.Warnf(ctx, "skip BCS queries: missing tenant for cluster %s, workspace IDs: %v",
				c.meta.ClusterID, workspaceIDs)
		}
	}
	slices.SortFunc(
		clusters,
		func(a, b *clusterBinding) int { return cmp.Compare(a.meta.ClusterID, b.meta.ClusterID) },
	)
	return clusters
}
