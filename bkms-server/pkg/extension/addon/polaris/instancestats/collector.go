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

// Package instancestats 按环境统计北极星实例数（健康 / 隔离 / 总数）。
//
// 匹配方式与实例列表一致：同一北极星服务下的全部实例会混在一次查询结果里，
// 通过「本环境主部署 Pod IP ∩ 配置 ServicePort」把实例归属到具体环境。
package instancestats

import (
	"context"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"

	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	polarisInfra "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/polaris"
)

// Stats 单个环境匹配到的北极星实例统计。
type Stats struct {
	// HealthyInstanceCount 健康实例数，健康指可接流量：isHealthy && !isIsolated && weight > 0
	HealthyInstanceCount int
	// HealthyInstanceWeight 健康实例的权重总和
	HealthyInstanceWeight int
	// IsolatedInstanceCount 被隔离（isIsolated）的实例数
	IsolatedInstanceCount int
	// TotalInstanceCount 匹配到本环境的实例总数
	TotalInstanceCount int
	// WeightOverriddenInstanceCount 本环境被单独设置过权重的实例数（Pod 注解 AnnotationKeyWeight）
	WeightOverriddenInstanceCount int
}

// Result 一次 Collect 的汇总结果。
type Result struct {
	// EnvStats 各环境匹配到的实例统计
	EnvStats map[string]Stats
	// TotalHealthyInstanceCount 北极星服务下全部健康实例数（含非平台注册）
	TotalHealthyInstanceCount int
	// TotalHealthyInstanceWeight 北极星服务下全部健康实例的权重总和
	TotalHealthyInstanceWeight int
}

// Collector 拉取并汇总北极星配置在各环境下的实例统计。
type Collector struct {
	db *mongo.Database
}

// NewCollector 创建统计器。
func NewCollector(db *mongo.Database) *Collector {
	return &Collector{db: db}
}

// Collect 返回配置关联各环境的实例统计，以及北极星服务全量健康实例数 / 权重。
// 未部署、或已标记部署但没有主部署记录的环境返回全 0；
// Pod / 北极星查询失败，以及部署记录查询的其它错误则整体报错。
func (c *Collector) Collect(
	ctx context.Context,
	appID string,
	config *polaris.PolarisConfig,
) (*Result, error) {
	envNames := config.TrackedEnvNames()
	envStats := make(map[string]Stats, len(envNames))

	// 同一配置下各环境共享同一个北极星服务，实例列表只需拉取一次
	var (
		instances  []*polarisInfra.Instance
		loadedInst bool
	)

	for _, envName := range envNames {
		// 未部署：没有 AppliedFields，不打集群 / 北极星，固定返回 0
		if !config.GetEnvState(envName).IsDeployed() {
			envStats[envName] = Stats{}
			continue
		}

		// 仅统计主部署（空泳道），与实例列表默认视图一致。
		// 配置已记为部署、但主部署记录不存在时（环境已清理或记录缺失），该环境按 0 返回，
		record, err := appmodeldeploy.GetLatestRecord(ctx, c.db, appID, envName, "")
		if err != nil {
			// immediate 模式下，如果用户绑定了未部署的环境，会导致配置标记为已部署，但实际没有主部署记录，
			if errors.Is(err, appmodeldeploy.ErrDeployRecordNotFound) {
				envStats[envName] = Stats{}
				continue
			}
			return nil, errors.Wrapf(err, "get latest deploy record for env %s", envName)
		}
		pods, err := listEnvPods(ctx, record)
		if err != nil {
			return nil, errors.Wrapf(err, "list pod IPs for env %s", envName)
		}

		if !loadedInst {
			instances, err = c.getInstances(ctx, config)
			if err != nil {
				return nil, errors.Wrapf(
					err,
					"get polaris instances for service %s/%s",
					config.PolarisNamespace,
					config.PolarisName,
				)
			}
			loadedInst = true
		}

		// 用本环境 Pod IP 集合从全量北极星实例中筛出属于该环境的子集
		stats := CountMatched(pods.ips, config.ServicePort, instances)
		stats.WeightOverriddenInstanceCount = pods.weightOverriddenCount
		envStats[envName] = stats
	}

	healthyCount, healthyWeight := summarizeHealthy(instances)
	return &Result{
		EnvStats:                   envStats,
		TotalHealthyInstanceCount:  healthyCount,
		TotalHealthyInstanceWeight: healthyWeight,
	}, nil
}

// getInstances 从配置固定的接入点查询北极星服务的全部实例
func (c *Collector) getInstances(
	ctx context.Context,
	config *polaris.PolarisConfig,
) ([]*polarisInfra.Instance, error) {
	ap, err := accesspoint.NewResolver(c.db).ResolveForPolarisConfig(ctx, config)
	if err != nil {
		return nil, errors.Wrap(err, "resolve polaris access point")
	}
	instances, err := polarisInfra.GetInstances(ctx, ap.SDKEndpoint(), config.PolarisNamespace, config.PolarisName)
	if err != nil {
		return nil, errors.Wrap(err, "get instances")
	}
	return instances, nil
}

// CountMatched 按 Pod IP + 服务端口匹配北极星实例并统计。
//
// 匹配规则（与 InstanceMatcher 一致）：
//  1. 实例 IP 落在本环境 Pod IP 集合中
//  2. 实例 Port 等于配置的 ServicePort
//
// healthy 为 isHealthy && !isIsolated && weight > 0；isolated 为 isIsolated。
func CountMatched(
	podIPs map[string]struct{},
	servicePort int32,
	instances []*polarisInfra.Instance,
) Stats {
	matched := lo.Filter(instances, func(inst *polarisInfra.Instance, _ int) bool {
		if inst == nil {
			return false
		}
		_, ok := podIPs[inst.IP]
		// 与 InstanceMatcher 一致：经 int64 比较端口
		return ok && int64(inst.Port) == int64(servicePort)
	})

	stats := Stats{TotalInstanceCount: len(matched)}
	for _, inst := range matched {
		if inst.IsIsolated {
			stats.IsolatedInstanceCount++
		}
		if isHealthyInstance(inst) {
			stats.HealthyInstanceCount++
			stats.HealthyInstanceWeight += inst.Weight
		}
	}
	return stats
}

// summarizeHealthy 汇总北极星服务下全部健康实例的数量与权重（含非平台注册）。
func summarizeHealthy(instances []*polarisInfra.Instance) (count, weight int) {
	for _, inst := range instances {
		if !isHealthyInstance(inst) {
			continue
		}
		count++
		weight += inst.Weight
	}
	return count, weight
}

// isHealthyInstance 健康实例：isHealthy && !isIsolated && weight > 0（权重为 0 不接流量）。
func isHealthyInstance(inst *polarisInfra.Instance) bool {
	return inst != nil && inst.IsHealthy && !inst.IsIsolated && inst.Weight > 0
}

// envPods 单个环境主部署 Pod 的汇总信息。
type envPods struct {
	// ips 用于与北极星实例做 IP 匹配
	ips map[string]struct{}
	// weightOverriddenCount 被单独设置过权重的 Pod 数
	weightOverriddenCount int
}

// listEnvPods 根据主部署记录拉取该环境全部 Pod，提取 podIP 集合与权重覆盖数量。
func listEnvPods(ctx context.Context, record *appmodeldeploy.Record) (*envPods, error) {
	clusterCfg, err := cluster.NewConfigForWorkspace(ctx, record.WorkspaceID, record.ClusterID)
	if err != nil {
		return nil, errors.Wrap(err, "build cluster config")
	}
	client := k8sclient.NewWithGVR(clusterCfg, gvr.Po)
	labelSelector := labels.SelectorFromSet(record.LabelSelector).String()
	pods, err := client.List(ctx, record.Namespace, metav1.ListOptions{LabelSelector: labelSelector})
	if err != nil {
		return nil, errors.Wrapf(
			err,
			"list namespace %s labelsSelector [%s] pods",
			record.Namespace,
			labelSelector,
		)
	}

	ips := lo.FilterMap(pods.Items, func(pod unstructured.Unstructured, _ int) (string, bool) {
		ip := mapx.GetStr(pod.Object, "status.podIP")
		return ip, ip != ""
	})
	// 平台侧覆盖单实例权重的唯一入口是给 Pod 打 AnnotationKeyWeight 注解
	weightOverriddenCount := lo.CountBy(pods.Items, func(pod unstructured.Unstructured) bool {
		_, ok := pod.GetAnnotations()[polaris.AnnotationKeyWeight]
		return ok
	})
	return &envPods{
		ips: lo.SliceToMap(ips, func(ip string) (string, struct{}) {
			return ip, struct{}{}
		}),
		weightOverriddenCount: weightOverriddenCount,
	}, nil
}
