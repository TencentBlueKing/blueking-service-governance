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
	"sync"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

func clusterQueries(clusterID string) map[string]string {
	// CPU/内存使用 BCS_SYSTEM 指标以与 BCS 集群概览口径一致；
	// Service IP 统计 BK_MONITOR 中已分配 ClusterIP 的 Service（排除 Headless Service）。
	return map[string]string{
		"cpu_total":      fmt.Sprintf(`bcs:cluster:cpu:total{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"cpu_request":    fmt.Sprintf(`bcs:cluster:cpu:request{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"cpu_used":       fmt.Sprintf(`bcs:cluster:cpu:used{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"memory_total":   fmt.Sprintf(`bcs:cluster:memory:total{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"memory_request": fmt.Sprintf(`bcs:cluster:memory:request{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"memory_used":    fmt.Sprintf(`bcs:cluster:memory:used{cluster_id="%s", provider="BCS_SYSTEM"}`, clusterID),
		"service_ip_used": fmt.Sprintf(
			`count(kube_service_info{cluster_id="%s", provider="BK_MONITOR", cluster_ip!="", cluster_ip!="None"})`,
			clusterID,
		),
	}
}

func clusterMetrics(clusterID string, results metricSamples) *ClusterCapacity {
	sum := func(samples []bcs.MonitorSample) float64 {
		return lo.SumBy(samples, func(sample bcs.MonitorSample) float64 { return sample.Value })
	}

	// Used 表示已分配量（Request），Actual 表示实际使用量；内存由字节换算为 GiB，Service IP 上限在读取缓存后从当前网络配置计算。
	actual := func(name string, unit float64) *float64 {
		if len(results[name]) == 0 {
			return nil
		}
		return lo.ToPtr(Round2(sum(results[name]) / unit))
	}
	return &ClusterCapacity{
		ClusterID: clusterID,
		CPU: ResourceUsage{
			Total:  Round2(sum(results["cpu_total"])),
			Used:   Round2(sum(results["cpu_request"])),
			Actual: actual("cpu_used", 1),
		},
		Memory: ResourceUsage{
			Total:  Round2(sum(results["memory_total"]) / bytesPerGiB),
			Used:   Round2(sum(results["memory_request"]) / bytesPerGiB),
			Actual: actual("memory_used", bytesPerGiB),
		},
		ServiceIP: ResourceUsage{
			Used: math.Round(sum(results["service_ip_used"])),
		},
		UpdatedAt: time.Now().UTC(),
	}
}

// queryMonitorBatch 限制同一 Service 的监控请求总并发数，避免多个集群同时查询压垮监控服务。
func (s *Service) queryMonitorBatch(
	ctx context.Context,
	meta ClusterMeta,
	queries map[string]string,
) (metricSamples, error) {
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "init bcs client")
	}
	results := make(metricSamples, len(queries))
	// 一组指标必须完整才能缓存。等待所有请求结束。
	var group errgroup.Group
	var mu sync.Mutex
	for name, query := range queries {
		group.Go(func() error {
			select {
			case s.monitorSlots <- struct{}{}:
				defer func() { <-s.monitorSlots }()
			case <-ctx.Done():
				return &MetricError{Name: name, Err: ctx.Err()}
			}
			samples, queryErr := client.MonitorQuery(ctx, meta.ProjectCode, query)
			if queryErr != nil {
				return &MetricError{Name: name, Err: queryErr}
			}
			mu.Lock()
			results[name] = samples
			mu.Unlock()
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, errors.Wrap(err, "query monitor batch")
	}
	return results, nil
}
