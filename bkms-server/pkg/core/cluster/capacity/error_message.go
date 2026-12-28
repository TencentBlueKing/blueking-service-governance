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
	"net"
	"net/http"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// FormatQueryError 按请求语言生成监控或元数据查询失败的提示，不暴露上游网关地址、响应体或 PromQL。
func FormatQueryError(ctx context.Context, err error, fallbackTarget string) string {
	if err == nil {
		return ""
	}
	target := fallbackTarget
	var metric *MetricError
	if errors.As(err, &metric) {
		switch metric.Name {
		case MetricClusterOverview:
			target = i18n.T(ctx, "cluster resource metrics")
		case MetricServiceIPUsed:
			target = i18n.T(ctx, "Service IP usage")
		case MetricPodStatusPhase, MetricPodStatusReady:
			target = i18n.T(ctx, "namespace pod counts")
		case MetricCPURequests:
			target = i18n.T(ctx, "namespace CPU requests")
		case MetricCPULimits:
			target = i18n.T(ctx, "namespace CPU limits")
		case MetricMemoryRequests:
			target = i18n.T(ctx, "namespace memory requests")
		case MetricMemoryLimits:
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
		case monitorErr.ErrorType == "timeout" ||
			monitorErr.StatusCode == http.StatusGatewayTimeout ||
			monitorErr.StatusCode == http.StatusRequestTimeout:
			return i18n.T(ctx, "query for %s timed out", target)
		case monitorErr.StatusCode == http.StatusServiceUnavailable || monitorErr.StatusCode == http.StatusBadGateway:
			return i18n.T(ctx, "failed to query %s: monitoring service unavailable", target)
		}
	}
	return i18n.T(ctx, "failed to query %s", target)
}
