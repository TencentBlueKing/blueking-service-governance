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

// GetClusterCapacity 查询集群的 CPU、内存和 Service IP 容量。
func GetClusterCapacity(ctx context.Context, meta ClusterMeta) (*ClusterCapacity, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	// 平台汇总可能跨租户，调用方需将目标空间的租户 ID 写入 ctx，才能选用对应的虚拟账号。
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrapf(err, "init bcs client for cluster %s", meta.ClusterID)
	}

	// CPU 和内存沿用 BCS 概览口径。概览不含 Service IP，两项并发查询，任一失败时取消另一项。
	group, queryCtx := errgroup.WithContext(ctx)
	var overview *bcs.ClusterOverview
	var serviceIPUsed float64
	group.Go(func() error {
		data, err := client.GetClusterOverview(queryCtx, meta.ProjectCode, meta.ClusterID)
		if err != nil {
			return &MetricError{Name: MetricClusterOverview, Err: err}
		}
		overview = data
		return nil
	})
	group.Go(func() error {
		used, err := fetchServiceIPUsage(queryCtx, client, meta)
		if err != nil {
			return &MetricError{Name: MetricServiceIPUsed, Err: err}
		}
		serviceIPUsed = used
		return nil
	})
	if err := group.Wait(); err != nil {
		return nil, errors.Wrapf(err, "load capacity for cluster %s", meta.ClusterID)
	}

	return &ClusterCapacity{
		ClusterID: meta.ClusterID,
		CPU:       overviewUsage(overview.CPU, 1),
		Memory:    overviewUsage(overview.MemoryBytes, bytesPerGiB),
		ServiceIP: ServiceIPUsage{
			Total: CalcMaxServiceIPs(meta.NetworkSettings),
			Used:  serviceIPUsed,
		},
		UpdatedAt: time.Now().UTC(),
	}, nil
}

// overviewUsage 将 BCS 概览转换为 BKMS 的资源用量。
func overviewUsage(usage bcs.OverviewUsage, unit float64) ResourceUsage {
	// CPU 保留核数，内存先换算为 GiB 再舍入。
	return ResourceUsage{
		Total:    Round2(usage.Total / unit),
		Requests: Round2(usage.Request / unit),
		Used:     Round2(usage.Used / unit),
	}
}

// Round2 保留 2 位小数，消除浮点运算尾数噪音。
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}
