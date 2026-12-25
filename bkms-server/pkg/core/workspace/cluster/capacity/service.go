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

// GetClusterCapacity 查询集群的 CPU、内存和 Service IP 容量。
func (s *Service) GetClusterCapacity(ctx context.Context, meta ClusterMeta) (*ClusterCapacity, error) {
	var result ClusterCapacity
	// 共享集群可关联多个项目。概览和监控查询都携带项目身份，缓存也按项目隔离。
	key := "capacity:" + meta.ProjectCode + ":" + meta.ClusterID
	err := s.loadMetrics(ctx, key, &result, func(ctx context.Context) (any, error) {
		return s.queryClusterCapacity(ctx, meta)
	})
	if err != nil {
		return nil, errors.Wrapf(err, "load capacity for cluster %s", meta.ClusterID)
	}
	// 只缓存监控结果。即使命中缓存，也按本次集群列表中的网络配置计算 Service IP 总量。
	result.ServiceIP.Total = CalcMaxServiceIPs(meta.NetworkSettings)
	return &result, nil
}

// loadMetrics 通过 Once 合并同一键的并发查询，并为每个调用方单独解码结果。
func (s *Service) loadMetrics(
	ctx context.Context, key string, dest any, fetch func(context.Context) (any, error),
) error {
	// 使用独立超时，避免首个请求取消时中断其他调用方等待的查询。
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultQueryTimeout)
	defer cancel()
	return s.cache.Once(queryCtx, cache.NewStringKey(key), dest, defaultCacheTTL, fetch)
}

// CalcMaxServiceIPs 优先使用项目集群列表中的 MaxServiceNum，无法确定上限时返回 0。
// 校验集群归属时已取得网络配置，但 BCS 项目集群列表不补算上限。为避免逐集群查询详情，
// 缺少 MaxServiceNum 时，本地采用与 BCS 集群详情接口相同的 CIDR 换算逻辑：
// 根据 ServiceIPv4CIDR 计算 IPv4 地址总数 2^(32-前缀长度)。参见 BCS v1.31.0-alpha.133：
// https://github.com/TencentBlueKing/bk-bcs/blob/v1.31.0-alpha.133/bcs-services/bcs-cluster-manager/internal/actions/cluster/get.go#L67-L71
// https://github.com/TencentBlueKing/bk-bcs/blob/v1.31.0-alpha.133/bcs-services/bcs-cluster-manager/internal/utils/cidr.go#L155-L158
func CalcMaxServiceIPs(netSettings bcs.ClusterNetworkSettings) float64 {
	// 与 BCS 详情接口不同，这里不使用 CIDR 覆盖已有配置。虚拟集群的配置值不一定是实际生效的配额。
	if netSettings.MaxServiceNum > 0 {
		return float64(netSettings.MaxServiceNum)
	}
	_, ipNet, err := net.ParseCIDR(netSettings.ServiceIPv4CIDR)
	if err != nil {
		return 0
	}
	ones, bits := ipNet.Mask.Size()
	// 仅接受 IPv4 网段；/0 不作为有效的 Service 地址池配置。
	if bits != 32 || ones == 0 {
		return 0
	}
	// 与 BCS 一样统计整个网段的地址数，不扣减网络地址和广播地址。
	return math.Exp2(float64(bits - ones))
}

// Round2 保留 2 位小数，消除浮点运算尾数噪音。
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}
