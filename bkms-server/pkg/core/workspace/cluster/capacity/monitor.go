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
	"fmt"
	"math"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// queryClusterCapacity 使用 BCS 集群概览的 CPU、内存口径，概览未提供的 Service IP 单独查询。
func (s *Service) queryClusterCapacity(ctx context.Context, meta ClusterMeta) (*ClusterCapacity, error) {
	// 平台汇总可能跨租户，调用方需先将目标空间的租户 ID 写入 ctx，才能选用对应的虚拟账号。
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "init bcs client")
	}
	var group errgroup.Group
	var overview *bcs.ClusterOverview
	var serviceIPs float64
	// 由 BCS 根据集群类型和监控配置选择概览数据源，避免在 BKMS 重复实现选择逻辑。
	s.runMonitorQuery(ctx, &group, "cluster_overview", func() error {
		var queryErr error
		overview, queryErr = client.GetClusterOverview(ctx, meta.ProjectCode, meta.ClusterID)
		return queryErr
	})
	s.runMonitorQuery(ctx, &group, "service_ip_used", func() error {
		// 按已分配 ClusterIP 的 Service 统计，排除无 IP 的 ExternalName 和 ClusterIP 为 None 的 Headless Service。
		query := fmt.Sprintf(
			`count(kube_service_info{cluster_id=%q, provider="BK_MONITOR", cluster_ip!="", cluster_ip!="None"})`,
			meta.ClusterID,
		)
		samples, queryErr := client.MonitorQuery(ctx, meta.ProjectCode, query)
		if queryErr != nil {
			return queryErr
		}
		// 无分组的 count 最多返回一个样本。空向量按 0 处理，无法区分没有匹配项和监控未采集。
		if len(samples) > 1 {
			return errors.Errorf("expected a single Service IP count, got %d samples", len(samples))
		}
		if len(samples) == 1 {
			serviceIPs = samples[0].Value
		}
		return nil
	})
	// 两项查询全部成功后才组装缓存值，避免把失败项的零值当成真实用量。
	if err := group.Wait(); err != nil {
		return nil, errors.Wrap(err, "query cluster capacity")
	}
	return &ClusterCapacity{
		ClusterID: meta.ClusterID,
		CPU:       overviewUsage(overview.CPU, 1),
		Memory:    overviewUsage(overview.MemoryBytes, bytesPerGiB),
		ServiceIP: ResourceUsage{Used: math.Round(serviceIPs)},
		UpdatedAt: time.Now().UTC(),
	}, nil
}

// overviewUsage 将 BCS 概览转换为 BKMS 的资源用量。
func overviewUsage(usage bcs.OverviewUsage, unit float64) ResourceUsage {
	// BKMS 的 Used 对应申请量，Actual 对应实际使用量。CPU 保留核数，内存先换算为 GiB 再舍入。
	return ResourceUsage{
		Total:  Round2(usage.Total / unit),
		Used:   Round2(usage.Request / unit),
		Actual: lo.ToPtr(Round2(usage.Used / unit)),
	}
}

// runMonitorQuery 在同一 Service 内限制跨集群的监控请求总并发，保留失败来源。
func (s *Service) runMonitorQuery(ctx context.Context, group *errgroup.Group, name string, query func() error) {
	group.Go(func() error {
		// 所有集群共用并发额度，等待空位的时间也计入本次查询超时。
		select {
		case s.monitorSlots <- struct{}{}:
			defer func() { <-s.monitorSlots }()
		case <-ctx.Done():
			return &MetricError{Name: name, Err: ctx.Err()}
		}
		if err := query(); err != nil {
			return &MetricError{Name: name, Err: err}
		}
		return nil
	})
}
