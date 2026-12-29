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

package cluster

import (
	"context"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/sync/errgroup"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const maxClusterQueryConcurrency = 8

// WorkspaceClusterMgr 管理一个空间接入的集群：接入、移除、更换使用的 Token，以及校验集群是否已接入。
//
// 涉及的模型：workspace_clusters；接入与更换 Token 时读写 cluster_tokens，
// 列举与移除集群时读取 environments
type WorkspaceClusterMgr struct {
	workspaceID string
	clusters    *WorkspaceClusterStore
	envs        *store.GenericStore[envmodel.Environment]
	tokenMgr    *WorkspaceTokenMgr
}

// NewWorkspaceClusterMgr 创建空间的集群管理器
func NewWorkspaceClusterMgr(db *mongo.Database, workspaceID string) *WorkspaceClusterMgr {
	return &WorkspaceClusterMgr{
		workspaceID: workspaceID,
		clusters:    store.Of(db, WorkspaceClusterMeta),
		envs:        store.Of(db, envmodel.EnvMeta),
		tokenMgr:    NewWorkspaceTokenMgr(db, workspaceID),
	}
}

// List 返回空间已接入的集群、所用的 Token，以及各集群被哪些环境使用。
// tokenID 非空时只返回使用该 Token 的集群
func (m *WorkspaceClusterMgr) List(ctx context.Context, tokenID string) (*WorkspaceClusterListResult, error) {
	filter := InWorkspace(m.workspaceID)
	if tokenID = strings.TrimSpace(tokenID); tokenID != "" {
		filter = ByToken(m.workspaceID, tokenID)
	}
	wcs, err := m.clusters.List(ctx, filter, store.Asc("createdAt"))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", m.workspaceID)
	}
	tokenResult, err := m.tokenMgr.List(ctx)
	if err != nil {
		return nil, errors.Wrapf(err, "list cluster tokens of workspace %s", m.workspaceID)
	}
	envs, err := m.envsByCluster(ctx)
	if err != nil {
		return nil, err
	}
	return &WorkspaceClusterListResult{
		Clusters: wcs,
		Tokens: lo.SliceToMap(
			tokenResult.Tokens,
			func(t ClusterToken) (string, ClusterToken) { return t.ID.Hex(), t },
		),
		Envs: envs,
	}, nil
}

// ListCandidates 返回空间关联的 BCS 项目下的全部集群（含共享集群），并标记是否已接入
func (m *WorkspaceClusterMgr) ListCandidates(ctx context.Context, bcsProjectID string) ([]Candidate, error) {
	clusters, err := listProjectClusters(ctx, bcsProjectID)
	if err != nil {
		return nil, err
	}
	wcs, err := m.clusters.List(ctx, InWorkspace(m.workspaceID), store.SelectFields("clusterID"))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", m.workspaceID)
	}
	registered := lo.SliceToMap(wcs, func(a WorkspaceCluster) (string, bool) { return a.ClusterID, true })
	return lo.Map(clusters, func(c bcs.Cluster, _ int) Candidate {
		return Candidate{Cluster: c, Registered: registered[c.ID]}
	}), nil
}

// ListAvailable 返回空间可以使用的集群（含共享集群），顺序与 BCS 返回的一致：
// 开关打开时只含已接入空间的集群，未接入的集群没有可用的 Token；开关关闭时为 BCS 项目下的全部集群
func (m *WorkspaceClusterMgr) ListAvailable(ctx context.Context, bcsProjectID string) ([]bcs.Cluster, error) {
	clusters, err := listProjectClusters(ctx, bcsProjectID)
	if err != nil {
		return nil, err
	}
	if !config.WorkspaceClusterTokensEnabled() || len(clusters) == 0 {
		return clusters, nil
	}
	registered, err := m.MapByClusterID(ctx)
	if err != nil {
		return nil, err
	}
	return lo.Filter(clusters, func(c bcs.Cluster, _ int) bool { return lo.HasKey(registered, c.ID) }), nil
}

// GetAvailable 返回空间可以使用的指定集群：集群不属于 BCS 项目时返回 ErrClusterNotInProject；
// 开关打开且集群未接入空间时返回 ErrClusterNotRegistered
func (m *WorkspaceClusterMgr) GetAvailable(ctx context.Context, bcsProjectID, clusterID string) (*bcs.Cluster, error) {
	byID, err := projectClustersByID(ctx, bcsProjectID, []string{clusterID})
	if err != nil {
		return nil, err
	}
	if err = m.CheckRegisteredIfRequired(ctx, clusterID); err != nil {
		return nil, err
	}
	c := byID[clusterID]
	return &c, nil
}

// Register 把 BCS 项目下的集群接入空间。集群不属于项目时返回 ErrClusterNotInProject，
// 已接入时返回 ErrWorkspaceClusterExists；ref 为新 Token 时先登记 Token
func (m *WorkspaceClusterMgr) Register(
	ctx context.Context, bcsProjectID string, clusterIDs []string, ref TokenRef,
) (*RegisterResult, error) {
	ref, err := normalizeRef(ref)
	if err != nil {
		return nil, err
	}
	clusterIDs = lo.Uniq(
		lo.Compact(lo.Map(clusterIDs, func(id string, _ int) string { return strings.TrimSpace(id) })),
	)
	if len(clusterIDs) == 0 {
		return nil, errors.Wrap(ErrClusterNotInProject, "no cluster to register")
	}
	clusters, err := projectClustersByID(ctx, bcsProjectID, clusterIDs)
	if err != nil {
		return nil, err
	}
	existing, err := m.clusters.List(ctx, InWorkspace(m.workspaceID),
		store.Filter(bson.M{"clusterID": bson.M{"$in": clusterIDs}}), store.SelectFields("clusterID"))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", m.workspaceID)
	}
	if len(existing) > 0 {
		return nil, errors.Wrapf(ErrWorkspaceClusterExists, "clusters %v in workspace %s",
			lo.Map(existing, func(a WorkspaceCluster, _ int) string { return a.ClusterID }), m.workspaceID)
	}

	envs, err := m.envsByCluster(ctx, store.Filter(bson.M{"cluster.clusterID": bson.M{"$in": clusterIDs}}))
	if err != nil {
		return nil, err
	}

	token, tokenCreated, err := m.tokenMgr.getOrCreate(ctx, ref)
	if err != nil {
		return nil, err
	}
	username := auth.MustGetUser(ctx).ID
	docs := lo.Map(clusterIDs, func(id string, _ int) *WorkspaceCluster {
		return &WorkspaceCluster{
			WorkspaceID: m.workspaceID,
			ClusterID:   id,
			ClusterName: clusters[id].Name,
			IsShared:    clusters[id].IsShared,
			TokenID:     token.ID.Hex(),
			Creator:     username,
			Updater:     username,
		}
	})
	if err = m.clusters.CreateMany(ctx, docs); err != nil {
		// 唯一键冲突前的文档已写入，回滚本次写入的记录，避免部分接入
		m.deleteClusters(ctx, docs)
		if tokenCreated {
			m.tokenMgr.discard(ctx, token)
		}
		return nil, errors.Wrapf(err, "create workspace clusters in workspace %s", m.workspaceID)
	}
	// 与删除 Token 并发时，写入期间 Token 可能已被删除，此时撤销本次接入
	if err = m.tokenMgr.ensureExists(ctx, token.ID); err != nil {
		m.deleteClusters(ctx, docs)
		return nil, err
	}
	return &RegisterResult{
		Clusters:     lo.FromSlicePtr(docs),
		Token:        token,
		TokenCreated: tokenCreated,
		Envs:         envs,
	}, nil
}

// SwitchToken 更换集群使用的 Token
func (m *WorkspaceClusterMgr) SwitchToken(
	ctx context.Context, clusterID string, ref TokenRef,
) (*SwitchTokenResult, error) {
	ref, err := normalizeRef(ref)
	if err != nil {
		return nil, err
	}
	before, err := m.clusters.Get(ctx, ByCluster(m.workspaceID, clusterID))
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace cluster %s in workspace %s", clusterID, m.workspaceID)
	}
	token, tokenCreated, err := m.tokenMgr.getOrCreate(ctx, ref)
	if err != nil {
		return nil, err
	}
	result := &SwitchTokenResult{Before: before, After: lo.ToPtr(*before), Token: token, TokenCreated: tokenCreated}
	if before.TokenID == token.ID.Hex() {
		return result, nil
	}
	result.After.TokenID, result.After.Updater = token.ID.Hex(), auth.MustGetUser(ctx).ID
	err = m.clusters.Update(ctx, result.After, store.ByID(before.ID), store.UpdateSelected("tokenID", "updater"))
	if err != nil {
		if tokenCreated {
			m.tokenMgr.discard(ctx, token)
		}
		return nil, errors.Wrapf(err, "switch token of cluster %s in workspace %s", clusterID, m.workspaceID)
	}
	if err = m.tokenMgr.ensureExists(ctx, token.ID); err != nil {
		if rollbackErr := m.clusters.Update(ctx, before, store.ByID(before.ID),
			store.UpdateSelected("tokenID", "updater")); rollbackErr != nil {
			log.Errorf(ctx, "rollback token of cluster %s in workspace %s: %v", clusterID, m.workspaceID, rollbackErr)
		}
		return nil, err
	}
	return result, nil
}

// Remove 移除空间接入的集群。集群仍被环境（含特性环境）使用时返回 ClusterInUseError；
// 没有环境时再执行 PreRemoveHook，由其他模块检查集群是否仍被自身使用
func (m *WorkspaceClusterMgr) Remove(ctx context.Context, clusterID string) (*WorkspaceCluster, error) {
	wc, err := m.clusters.Get(ctx, ByCluster(m.workspaceID, clusterID))
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace cluster %s in workspace %s", clusterID, m.workspaceID)
	}
	envs, err := m.ListEnvs(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	if len(envs) > 0 {
		return nil, &ClusterInUseError{
			Envs: lo.Map(envs, func(e ClusterEnv, _ int) EnvRef {
				return EnvRef{Name: e.Name, DisplayName: e.DisplayName}
			}),
		}
	}
	if err = runPreRemoveHooks(ctx, m.workspaceID, clusterID); err != nil {
		return nil, err
	}
	if err = m.clusters.Delete(ctx, store.ByID(wc.ID)); err != nil {
		return nil, errors.Wrapf(err, "delete workspace cluster %s in workspace %s", clusterID, m.workspaceID)
	}
	return wc, nil
}

// ListCapacities 复用空间可用集群范围，批量加载环境，按项目集群顺序返回资源水位。
func (m *WorkspaceClusterMgr) ListCapacities(
	ctx context.Context, bcsProjectID, bcsProjectCode string,
) ([]ClusterCapacityResult, error) {
	clusters, err := m.ListAvailable(ctx, bcsProjectID)
	if err != nil {
		return nil, errors.Wrap(err, "list available clusters for capacity")
	}
	if len(clusters) == 0 {
		return []ClusterCapacityResult{}, nil
	}
	envs, err := m.envsByCluster(ctx)
	if err != nil {
		return nil, err
	}

	// 单个集群监控失败不取消其他查询，每个任务只写自己的结果。
	items := make([]ClusterCapacityResult, len(clusters))
	var group errgroup.Group
	group.SetLimit(maxClusterQueryConcurrency)
	for i, c := range clusters {
		if ctx.Err() != nil {
			break
		}
		group.Go(func() error {
			if ctx.Err() == nil {
				items[i] = queryClusterCapacity(ctx, c, bcsProjectCode, envs[c.ID])
				if items[i].Err != nil {
					log.Warnf(ctx, "get cluster %s capacity in workspace %s: %v", c.ID, m.workspaceID, items[i].Err)
				}
			}
			return nil
		})
	}
	_ = group.Wait()
	if err := ctx.Err(); err != nil {
		return nil, errors.Wrap(err, "list workspace cluster capacities")
	}
	return items, nil
}

// GetCapacity 返回空间内指定集群的资源使用情况及该空间内使用该集群的环境列表。
// 集群不属于空间关联的 BCS 项目时返回 ErrClusterNotInProject。
func (m *WorkspaceClusterMgr) GetCapacity(
	ctx context.Context, bcsProjectID, bcsProjectCode, clusterID string,
) (*ClusterCapacityResult, error) {
	byID, err := projectClustersByID(ctx, bcsProjectID, []string{clusterID})
	if err != nil {
		return nil, err
	}
	bcsCluster := byID[clusterID]

	envs, err := m.ListEnvs(ctx, clusterID)
	if err != nil {
		return nil, err
	}

	item := queryClusterCapacity(ctx, bcsCluster, bcsProjectCode, envs)
	if item.Err != nil {
		return nil, errors.Wrapf(item.Err, "get capacity for cluster %s in workspace %s", clusterID, m.workspaceID)
	}
	return &item, nil
}

func queryClusterCapacity(
	ctx context.Context, bcsCluster bcs.Cluster, bcsProjectCode string, envs []ClusterEnv,
) ClusterCapacityResult {
	capOut, err := capacity.GetClusterCapacity(ctx, capacity.ClusterMeta{
		ClusterID:       bcsCluster.ID,
		ProjectCode:     bcsProjectCode,
		NetworkSettings: bcsCluster.NetworkSettings,
	})
	if capOut == nil {
		capOut = &capacity.ClusterCapacity{ClusterID: bcsCluster.ID}
	}
	return ClusterCapacityResult{
		ClusterName: bcsCluster.Name,
		ProjectCode: bcsProjectCode,
		Capacity:    capOut,
		Envs:        envs,
		Err:         err,
	}
}

// ListEnvs 返回空间内使用该集群的环境（含特性环境），按创建时间排序
func (m *WorkspaceClusterMgr) ListEnvs(ctx context.Context, clusterID string) ([]ClusterEnv, error) {
	grouped, err := m.envsByCluster(ctx, store.Where("cluster.clusterID", clusterID))
	if err != nil {
		return nil, err
	}
	envs := grouped[clusterID]
	if envs == nil {
		return []ClusterEnv{}, nil
	}
	return envs, nil
}

// Get 返回空间集群，未接入时返回 ErrClusterNotRegistered
func (m *WorkspaceClusterMgr) Get(ctx context.Context, clusterID string) (*WorkspaceCluster, error) {
	return getRegisteredCluster(ctx, m.clusters, m.workspaceID, clusterID)
}

// CheckRegisteredIfRequired 开关打开时校验集群已接入空间，未接入返回 ErrClusterNotRegistered；开关关闭时不校验
func (m *WorkspaceClusterMgr) CheckRegisteredIfRequired(ctx context.Context, clusterID string) error {
	if !config.WorkspaceClusterTokensEnabled() {
		return nil
	}
	_, err := m.Get(ctx, clusterID)
	return err
}

// MapByClusterID 返回空间已接入的集群，key 为集群 ID
func (m *WorkspaceClusterMgr) MapByClusterID(ctx context.Context) (map[string]WorkspaceCluster, error) {
	wcs, err := m.clusters.List(ctx, InWorkspace(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", m.workspaceID)
	}
	return lo.KeyBy(wcs, func(a WorkspaceCluster) string { return a.ClusterID }), nil
}

// envsByCluster 返回空间内各集群被哪些环境（含特性环境）使用，按环境创建时间排序。
// opts 用于进一步筛选环境。没有环境的集群不出现在结果里
func (m *WorkspaceClusterMgr) envsByCluster(ctx context.Context, opts ...store.Opt) (map[string][]ClusterEnv, error) {
	envs, err := m.envs.List(ctx, append([]store.Opt{
		envmodel.InWorkspace(m.workspaceID),
		store.Asc("createdAt"),
		store.SelectFields("name", "displayName", "type", "cluster"),
	}, opts...)...)
	if err != nil {
		return nil, errors.Wrapf(err, "list envs of workspace %s", m.workspaceID)
	}
	grouped := make(map[string][]ClusterEnv)
	for i := range envs {
		e := &envs[i]
		if e.Cluster.ClusterID == "" {
			continue
		}
		grouped[e.Cluster.ClusterID] = append(grouped[e.Cluster.ClusterID], ClusterEnv{
			ID:          e.ID.Hex(),
			Name:        e.Name,
			DisplayName: e.DisplayName,
			Type:        e.Type,
		})
	}
	return grouped, nil
}

// deleteClusters 删除本次写入的空间集群，失败只记录日志
func (m *WorkspaceClusterMgr) deleteClusters(ctx context.Context, docs []*WorkspaceCluster) {
	ids := lo.FilterMap(docs, func(d *WorkspaceCluster, _ int) (bson.ObjectID, bool) { return d.ID, !d.ID.IsZero() })
	if len(ids) == 0 {
		return
	}
	if _, err := m.clusters.DeleteMany(ctx, store.Filter(bson.M{"_id": bson.M{"$in": ids}})); err != nil {
		log.Errorf(ctx, "rollback workspace clusters %v: %v", ids, err)
	}
}

// getRegisteredCluster 返回空间集群，未接入时返回 ErrClusterNotRegistered
func getRegisteredCluster(
	ctx context.Context, clusters *WorkspaceClusterStore, workspaceID, clusterID string,
) (*WorkspaceCluster, error) {
	wc, err := clusters.Get(ctx, ByCluster(workspaceID, clusterID))
	if errors.Is(err, ErrWorkspaceClusterNotFound) {
		return nil, errors.Wrapf(ErrClusterNotRegistered, "cluster %s, workspace %s", clusterID, workspaceID)
	}
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace cluster %s in workspace %s", clusterID, workspaceID)
	}
	return wc, nil
}
