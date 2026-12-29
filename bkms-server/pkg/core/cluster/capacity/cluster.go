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
	"time"

	"github.com/pkg/errors"
	"golang.org/x/sync/errgroup"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

const (
	// bytesPerGiB 将 BCS 返回的内存字节换算为页面展示的 GiB。
	bytesPerGiB = 1024 * 1024 * 1024

	// defaultQueryTimeout 单个集群的资源查询超时上限，不延长调用方已有的截止时间。
	defaultQueryTimeout = 30 * time.Second
)

// GetClusterCapacity 并发查询 CPU、内存和 Service IP。仅 Service IP 查询失败时，
// 同时返回可用的 CPU、内存和错误，调用方不能把 ServiceIP.Used 的零值视为实际用量。
func GetClusterCapacity(ctx context.Context, meta ClusterMeta) (*ClusterCapacity, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	// 平台汇总可能跨租户，调用方需将目标空间的租户 ID 写入 ctx，才能选用对应的虚拟账号。
	client, err := bcs.New(platformaccount.MustGetCaller(timeoutCtx))
	if err != nil {
		return nil, errors.Wrapf(err, "init bcs client for cluster %s", meta.ClusterID)
	}

	group, queryCtx := errgroup.WithContext(timeoutCtx)
	result := &ClusterCapacity{ClusterID: meta.ClusterID}
	group.Go(func() error {
		overview, err := client.GetClusterOverview(queryCtx, meta.ProjectCode, meta.ClusterID)
		if err != nil {
			return &MetricError{Name: MetricClusterOverview, Err: err}
		}
		result.CPU = convertOverviewUsage(overview.CPU, 1)
		result.Memory = convertOverviewUsage(overview.MemoryBytes, bytesPerGiB)
		return nil
	})
	// Service IP 失败不取消概览查询；若概览失败则丢弃整个结果。
	var serviceIPErr error
	group.Go(func() error {
		result.ServiceIP.Total = CalcMaxServiceIPs(meta.NetworkSettings)
		result.ServiceIP.Used, serviceIPErr = fetchServiceIPUsage(queryCtx, client, meta)
		return nil
	})
	if err := group.Wait(); err != nil {
		return nil, errors.Wrapf(err, "load capacity for cluster %s", meta.ClusterID)
	}
	// 调用方取消整个请求时，不把监控中断当成单项指标失败。
	if err := ctx.Err(); err != nil {
		return nil, errors.Wrapf(err, "load capacity for cluster %s", meta.ClusterID)
	}

	result.UpdatedAt = time.Now().UTC()
	if serviceIPErr != nil {
		return result, &MetricError{Name: MetricServiceIPUsed, Err: serviceIPErr}
	}
	return result, nil
}

// convertOverviewUsage 将 BCS 概览转换为 BKMS 的资源用量（按 divisor 换算单位后保留 2 位小数）。
func convertOverviewUsage(usage bcs.OverviewUsage, divisor float64) ResourceUsage {
	// CPU 保留核数，内存先换算为 GiB 再舍入。
	return ResourceUsage{
		Total:    Round2(usage.Total / divisor),
		Requests: Round2(usage.Request / divisor),
		Used:     Round2(usage.Used / divisor),
	}
}

// Round2 保留 2 位小数，消除浮点运算尾数噪音。
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}
