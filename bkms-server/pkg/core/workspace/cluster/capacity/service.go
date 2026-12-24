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

package capacity

import (
	"context"
	"math"
	"net"
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache"
	rediscache "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/cache/redis"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

const (
	// maxMonitorConcurrency 同一 Service 同时向 BCS Monitor 发出的查询上限，避免多集群、多指标同时查询压垮监控服务。
	maxMonitorConcurrency = 32
	// bytesPerGiB 将监控返回的内存字节换算为页面展示的 GiB。
	bytesPerGiB = 1024 * 1024 * 1024

	// defaultCacheTTL 物理集群资源指标短缓存时间。过期后重新查询监控。
	defaultCacheTTL = 60 * time.Second

	// defaultQueryTimeout 缓存未命中时，查询监控并写回缓存的总超时。
	defaultQueryTimeout = 30 * time.Second
)

// Service 提供单个集群资源使用情况的查询与缓存服务。
type Service struct {
	cache        *rediscache.Cache
	monitorSlots chan struct{}
}

// NewService 创建集群资源使用情况查询服务。
func NewService() *Service {
	return &Service{
		monitorSlots: make(chan struct{}, maxMonitorConcurrency),
		cache:        rediscache.NewCache("cluster_capacity", rediscache.WithJSONCodec()),
	}
}

// GetClusterCapacity 查询单个集群的资源使用情况（CPU、内存、Service IP），结果在 Redis 中缓存 60 秒。
func (s *Service) GetClusterCapacity(ctx context.Context, meta ClusterMeta) (*ClusterCapacity, error) {
	var result ClusterCapacity
	err := s.loadMetrics(ctx, "capacity:"+meta.ClusterID, &result, func(ctx context.Context) (any, error) {
		samples, err := s.queryMonitorBatch(ctx, meta, clusterQueries(meta.ClusterID))
		if err != nil {
			return nil, err
		}
		// CPU、内存应返回数值样本，空向量不等于零；Service 数量为零时 count 可返回空向量。
		for name, values := range samples {
			if name != "service_ip_used" && len(values) == 0 {
				return nil, &MetricError{Name: name, Err: errors.New("no samples")}
			}
		}
		return clusterMetrics(meta.ClusterID, samples), nil
	})
	if err != nil {
		return nil, errors.Wrapf(err, "load capacity for cluster %s", meta.ClusterID)
	}
	// 网络配置来自当前项目，不能用上一次调用方的配置覆盖。
	result.ServiceIP.Total = CalcMaxServiceIPs(meta.NetworkSettings)
	return &result, nil
}

// loadMetrics 按物理集群共享指标。Once 合并同一键的并发查询，并为每个调用方单独解码结果。
func (s *Service) loadMetrics(
	ctx context.Context, key string, dest any, fetch func(context.Context) (any, error),
) error {
	// 使用独立超时，避免首个请求取消时中断其他调用方等待的查询。
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultQueryTimeout)
	defer cancel()
	return s.cache.Once(queryCtx, cache.NewStringKey(key), dest, defaultCacheTTL, fetch)
}

// CalcMaxServiceIPs 计算集群 Service IP 总数：优先取 MaxServiceNum，否则按 ServiceIPv4CIDR 掩码换算 2^(32-mask)。
func CalcMaxServiceIPs(netSettings bcs.ClusterNetworkSettings) float64 {
	if netSettings.MaxServiceNum > 0 {
		return float64(netSettings.MaxServiceNum)
	}
	_, ipNet, err := net.ParseCIDR(netSettings.ServiceIPv4CIDR)
	if err != nil || ipNet.IP.To4() == nil {
		return 0
	}
	ones, bits := ipNet.Mask.Size()
	if bits != 32 || ones <= 0 || ones > 32 {
		return 0
	}
	return math.Exp2(float64(bits - ones))
}

// Round2 保留 2 位小数，消除浮点运算尾数噪音。
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}
