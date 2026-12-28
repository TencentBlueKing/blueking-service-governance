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
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview"
)

// formatClusterErrors 按请求语言生成提示，不直接返回上游错误中的网关地址、响应体或 PromQL。
func formatClusterErrors(ctx context.Context, errs overview.ClusterErrors) string {
	if errors.Is(errs.MetadataErr, overview.ErrClusterTenantNotFound) {
		return i18n.T(ctx, "cannot determine tenant from cluster workspace bindings")
	}
	if errors.Is(errs.MetadataErr, overview.ErrClusterAccountNotFound) ||
		errors.Is(errs.CapacityErr, overview.ErrClusterAccountNotFound) ||
		errors.Is(errs.NamespaceErr, overview.ErrClusterAccountNotFound) {
		return i18n.T(ctx, "platform account is not configured for cluster tenant")
	}
	var metadataMsg string
	if errors.Is(errs.MetadataErr, overview.ErrClusterProjectNotFound) {
		metadataMsg = i18n.T(ctx, "cluster workspace is not bound to a BCS project")
	} else {
		metadataMsg = capacity.FormatQueryError(ctx, errs.MetadataErr, i18n.T(ctx, "cluster metadata"))
	}
	messages := []string{
		metadataMsg,
		capacity.FormatQueryError(ctx, errs.CapacityErr, i18n.T(ctx, "cluster resource metrics")),
		capacity.FormatQueryError(ctx, errs.NamespaceErr, i18n.T(ctx, "namespace metrics")),
	}
	return strings.Join(lo.Uniq(lo.Compact(messages)), "; ")
}
