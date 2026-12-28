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

package serializer

import (
	"context"
	"net"
	"net/http"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview"
)

// formatClusterErrors 按请求语言生成提示，不直接返回上游错误中的网关地址、响应体或 PromQL。
func formatClusterErrors(ctx context.Context, errs overview.ClusterErrors) string {
	if errors.Is(errs.MetadataErr, overview.ErrClusterTenantNotFound) {
		return i18n.T(ctx, "cannot determine tenant from cluster workspace bindings")
	}
	messages := []string{
		queryErrorMessage(ctx, errs.MetadataErr, i18n.T(ctx, "cluster metadata")),
		queryErrorMessage(ctx, errs.CapacityErr, i18n.T(ctx, "cluster resource metrics")),
		queryErrorMessage(ctx, errs.NamespaceErr, i18n.T(ctx, "namespace metrics")),
	}
	return strings.Join(lo.Uniq(lo.Compact(messages)), "; ")
}

func queryErrorMessage(ctx context.Context, err error, target string) string {
	if err == nil {
		return ""
	}
	var metric *capacity.MetricError
	if errors.As(err, &metric) {
		switch metric.Name {
		case capacity.MetricClusterOverview:
			target = i18n.T(ctx, "cluster resource metrics")
		case capacity.MetricServiceIPUsed:
			target = i18n.T(ctx, "Service IP usage")
		case capacity.MetricPodStatusPhase, capacity.MetricPodStatusReady:
			target = i18n.T(ctx, "namespace pod counts")
		case capacity.MetricCPURequests:
			target = i18n.T(ctx, "namespace CPU requests")
		case capacity.MetricCPULimits:
			target = i18n.T(ctx, "namespace CPU limits")
		case capacity.MetricMemoryRequests:
			target = i18n.T(ctx, "namespace memory requests")
		case capacity.MetricMemoryLimits:
			target = i18n.T(ctx, "namespace memory limits")
		}
	}
	var networkErr net.Error
	var monitorErr *bcs.MonitorError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkErr) && networkErr.Timeout():
		return i18n.T(ctx, "query for %s timed out", target)
	case errors.As(err, &monitorErr):
		switch {
		case monitorErr.StatusCode == http.StatusForbidden || monitorErr.StatusCode == http.StatusUnauthorized:
			return i18n.T(ctx, "permission denied when querying %s", target)
		case monitorErr.ErrorType == "timeout" || monitorErr.StatusCode == http.StatusGatewayTimeout || monitorErr.StatusCode == http.StatusRequestTimeout:
			return i18n.T(ctx, "query for %s timed out", target)
		case monitorErr.StatusCode == http.StatusServiceUnavailable || monitorErr.StatusCode == http.StatusBadGateway:
			return i18n.T(ctx, "failed to query %s: monitoring service unavailable", target)
		}
	}
	return i18n.T(ctx, "failed to query %s", target)
}
