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
	"maps"
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// Service 提供平台管理视角的运营总览与集群/空间资源使用情况查询。
// 平台管理需要跨租户展示，所有存储查询均显式传 store.TenantAll()。
type Service struct {
	db             *mongo.Database
	workspaceStore *bkmsworkspace.WorkspaceStore
	envStore       *store.GenericStore[envmodel.Environment]
}

// NewService 创建平台运营总览服务，复用空间侧的集群容量查询逻辑。
func NewService(db *mongo.Database) *Service {
	return &Service{
		db:             db,
		workspaceStore: store.Of(db, bkmsworkspace.Meta),
		envStore:       store.Of(db, envmodel.EnvMeta),
	}
}

// listClusterBindings 按物理集群归集绑定关系。指定集群时只加载该集群的环境及关联空间。
func (s *Service) listClusterBindings(
	ctx context.Context, clusterID string,
) ([]bkmsworkspace.Workspace, []envmodel.Environment, []*clusterBinding, error) {
	// 共享集群可能有多个可用的项目。按创建时间和 ID 固定遍历顺序，确保列表和详情选中同一项目。
	envOpts := []store.Opt{
		store.Asc("createdAt"),
		store.Asc("_id"),
		store.SelectFields("name", "displayName", "type", "workspaceID", "cluster"),
		store.TenantAll(),
	}
	if clusterID != "" {
		envOpts = append(envOpts, store.Where("cluster.clusterID", clusterID))
	}
	envs, err := s.envStore.List(ctx, envOpts...)
	if err != nil {
		return nil, nil, nil, errors.Wrap(err, "list bound environments")
	}

	// 全平台统计要包含尚未创建环境的空间，只有查询单个集群时才按绑定关系筛选空间。
	wsOpts := []store.Opt{
		store.Asc("id"),
		store.SelectFields("id", "tenantID", "displayName", "state",
			"bkSystems.bkBcsProjectID", "bkSystems.bkBcsProjectCode"),
		store.TenantAll(),
	}
	if clusterID != "" {
		if len(envs) == 0 {
			return nil, nil, nil, errors.Wrapf(ErrClusterNotFound, "cluster %s", clusterID)
		}
		ids := lo.Uniq(lo.Map(envs, func(e envmodel.Environment, _ int) string { return e.WorkspaceID }))
		wsOpts = append(wsOpts, store.Where("id", bson.M{"$in": ids}))
	}
	workspaces, err := s.workspaceStore.List(ctx, wsOpts...)
	if err != nil {
		return nil, nil, nil, errors.Wrap(err, "list workspaces for cluster bindings")
	}
	return workspaces, envs, collectBoundClusters(ctx, envs, workspaces), nil
}

// GetStatistics 汇总平台基础资源数量（空间、应用、环境、集群），仅查询数据库，不调用外部监控。
func (s *Service) GetStatistics(ctx context.Context) (*PlatStatistics, error) {
	// 只读取分组计数，不加载、排序环境明细或构造集群绑定。
	type groupCount struct {
		Key   string `bson:"_id"`
		Count int    `bson:"count"`
	}
	states, err := store.Aggregate[groupCount](ctx, s.workspaceStore, mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$state", "count": bson.M{"$sum": 1}}}},
	}, store.TenantAll())
	if err != nil {
		return nil, errors.Wrap(err, "count workspaces by state")
	}
	clusters, err := store.Aggregate[groupCount](ctx, s.envStore, mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": "$cluster.clusterID", "count": bson.M{"$sum": 1}}}},
	}, store.TenantAll())
	if err != nil {
		return nil, errors.Wrap(err, "count environments by cluster")
	}
	appCount, err := store.Of(s.db, bkmsapp.AppMeta).Count(ctx, store.TenantAll())
	if err != nil {
		return nil, errors.Wrap(err, "count all applications")
	}

	stats := &PlatStatistics{AppCount: int(appCount)}
	for _, row := range states {
		stats.WorkspaceCount += row.Count
		switch bkmsworkspace.State(row.Key) {
		case bkmsworkspace.StateReady:
			stats.ReadyWorkspaceCount += row.Count
		case bkmsworkspace.StateDisabled:
			stats.DisabledWorkspaceCount += row.Count
		}
	}
	for _, row := range clusters {
		stats.EnvCount += row.Count
		if row.Key != "" {
			stats.ClusterCount++
		}
	}
	return stats, nil
}

// ListClusterCapacities 获取所有被环境绑定的集群的资源使用情况列表。
func (s *Service) ListClusterCapacities(ctx context.Context) (*ClusterCapacityList, error) {
	_, _, clusters, err := s.listClusterBindings(ctx, "")
	if err != nil {
		return nil, err
	}
	// 先从 BCS 获取集群名称和网络配置，后者用于计算监控指标中没有的 Service IP 上限。
	loadClusterMetadata(ctx, clusters)
	loadClusterCapacities(ctx, clusters)
	if err := ctx.Err(); err != nil {
		return nil, errors.Wrap(err, "list cluster capacities")
	}
	list := &ClusterCapacityList{Results: make([]ClusterCapacityItem, len(clusters))}
	for i, c := range clusters {
		list.Results[i] = c.toCapacityItem()
		// 汇总仅统计 CPU 和内存，Service IP 不可用时仍保留这两项。
		if c.capacity == nil {
			list.Statistics.Incomplete = true
			continue
		}
		addResourceUsage(&list.Statistics.CPU, c.capacity.CPU)
		addResourceUsage(&list.Statistics.Memory, c.capacity.Memory)
	}
	return list, nil
}

// 集群明细已经保留两位小数，累加时消除浮点尾差。
func addResourceUsage(sum *capacity.ResourceUsage, usage capacity.ResourceUsage) {
	sum.Total = capacity.Round2(sum.Total + usage.Total)
	sum.Requests = capacity.Round2(sum.Requests + usage.Requests)
	sum.Used = capacity.Round2(sum.Used + usage.Used)
}

// GetClusterCapacity 获取平台视角下单个绑定集群的资源使用情况。
func (s *Service) GetClusterCapacity(ctx context.Context, clusterID string) (*ClusterCapacityItem, error) {
	if clusterID == "" {
		return nil, ErrClusterNotFound
	}
	_, _, clusters, err := s.listClusterBindings(ctx, clusterID)
	if err != nil {
		return nil, errors.Wrapf(err, "load bindings for cluster %s", clusterID)
	}
	// 指定集群无绑定时 listClusterBindings 已返回错误；多个环境绑定同一集群时也只会归集为一条。
	c := clusters[0]
	loadClusterMetadata(ctx, clusters)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, errors.Wrap(ctxErr, "load cluster metadata")
	}
	if c.metadataErr != nil {
		return nil, errors.Wrapf(c.metadataErr, "load metadata for cluster %s", clusterID)
	}
	// 校验并切换到目标集群所属租户的查询身份，避免跨租户回退为管理员身份。
	callCtx, err := contextForTenant(ctx, c.project.tenantID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve caller for cluster %s", clusterID)
	}
	c.capacity, c.capacityErr = capacity.GetClusterCapacity(callCtx, c.meta)
	if c.capacity == nil {
		return nil, errors.Wrapf(c.capacityErr, "get capacity for cluster %s", clusterID)
	}
	return lo.ToPtr(c.toCapacityItem()), nil
}

// ListWorkspaceResourceUsages 获取各空间的应用总数与资源申请量统计。
func (s *Service) ListWorkspaceResourceUsages(ctx context.Context) (*WorkspaceResourceUsageList, error) {
	workspaces, envs, clusters, err := s.listClusterBindings(ctx, "")
	if err != nil {
		return nil, err
	}
	wsIDs := lo.Map(workspaces, func(ws bkmsworkspace.Workspace, _ int) string { return ws.ID })
	appCounts, err := bkmsapp.CountByWorkspaceIDs(ctx, s.db, wsIDs, store.TenantAll())
	if err != nil {
		return nil, errors.Wrap(err, "count applications by workspace")
	}

	// 空间用量按命名空间汇总 Requests 和 Limits，不需要查询集群名称和网络配置。
	loadNamespaceUsages(ctx, clusters)
	if err := ctx.Err(); err != nil {
		return nil, errors.Wrap(err, "list workspace resource usages")
	}
	return aggregateWorkspaceUsages(workspaces, envs, clusters, appCounts), nil
}

// aggregateWorkspaceUsages 按空间汇总用量，平台实例数按集群和命名空间全局去重。
func aggregateWorkspaceUsages(
	workspaces []bkmsworkspace.Workspace, envs []envmodel.Environment,
	clusters []*clusterBinding, appCounts map[string]int,
) *WorkspaceResourceUsageList {
	byCluster := lo.KeyBy(clusters, func(c *clusterBinding) string { return c.meta.ClusterID })
	// 先按空间列表初始化结果，保证没有绑定集群的空间也能展示应用数和环境数。
	items := make([]WorkspaceResourceUsage, len(workspaces))
	byWS := make(map[string]*WorkspaceResourceUsage, len(workspaces))
	for i, ws := range workspaces {
		items[i] = WorkspaceResourceUsage{
			FailedClusters: []FailedCluster{},
			TenantID:       ws.TenantID,
			ID:             ws.ID,
			DisplayName:    ws.DisplayName,
			State:          string(ws.State),
			AppCount:       appCounts[ws.ID],
		}
		byWS[ws.ID] = &items[i]
	}
	// 环境数按环境逐个统计；每个空间内资源用量按（集群 ID，命名空间）去重，不能按环境重复累加。
	seenByWS := make(map[string]namespaceSet, len(workspaces))
	seenGlobal := make(namespaceSet, len(envs))
	var stats InstanceStatistics
	failures := make(map[string]map[string]ClusterErrors)
	for _, e := range envs {
		item := byWS[e.WorkspaceID]
		if item == nil {
			stats.Incomplete = true
			continue
		}
		item.EnvCount++
		id := e.Cluster.ClusterID
		seen := seenByWS[item.ID]
		if seen == nil {
			seen = make(namespaceSet)
			seenByWS[item.ID] = seen
		}
		if !seen.add(id, e.Cluster.Namespace) {
			continue
		}
		// 相同空间的多个命名空间可能涉及同一失败集群，按集群 ID 去重。
		c := byCluster[id]
		// 无法确定租户时不会发起监控查询，不能把缺失的用量当作零。
		if c.metadataErr != nil || c.namespaceErr != nil {
			stats.Incomplete = true
			if failures[item.ID] == nil {
				failures[item.ID] = make(map[string]ClusterErrors)
			}
			failures[item.ID][id] = c.errors()
			continue
		}
		u := c.namespaces[e.Cluster.Namespace]
		// 同一命名空间可出现在多个空间的明细里，但平台卡片只统计一次。
		if seenGlobal.add(id, e.Cluster.Namespace) {
			stats.InstanceCount += u.InstanceCount
			stats.RunningInstanceCount += u.RunningInstanceCount
			stats.AbnormalInstanceCount += u.AbnormalInstanceCount
			stats.PendingInstanceCount += u.PendingInstanceCount
		}
		item.InstanceCount += u.InstanceCount
		item.RunningInstanceCount += u.RunningInstanceCount
		item.AbnormalInstanceCount += u.AbnormalInstanceCount
		item.PendingInstanceCount += u.PendingInstanceCount
		item.CPURequestCores += u.CPURequestCores
		item.CPULimitCores += u.CPULimitCores
		item.MemoryRequestGiB += u.MemoryRequestGiB
		item.MemoryLimitGiB += u.MemoryLimitGiB
	}

	// 各命名空间的原始用量相加后再统一取两位小数，避免逐项舍入累积误差。
	for i := range items {
		item := &items[i]
		for _, id := range slices.Sorted(maps.Keys(failures[item.ID])) {
			item.FailedClusters = append(
				item.FailedClusters,
				FailedCluster{ClusterID: id, Errors: failures[item.ID][id]},
			)
		}
		item.CPURequestCores = capacity.Round2(item.CPURequestCores)
		item.CPULimitCores = capacity.Round2(item.CPULimitCores)
		item.MemoryRequestGiB = capacity.Round2(item.MemoryRequestGiB)
		item.MemoryLimitGiB = capacity.Round2(item.MemoryLimitGiB)
	}
	return &WorkspaceResourceUsageList{Statistics: stats, Results: items}
}
