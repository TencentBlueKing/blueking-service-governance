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

// Package apierrs 把发布策略与分批发布的领域错误映射为 API 错误的规则，供部署、实例、发布策略等 handler 共用
package apierrs

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
)

// Rules 发布策略与分批发布的业务错误。只映射现有 ErrCode，不附加详情码；集群返回的信息保留在错误链中。
// 未命中的错误（含 Rollout CR 读写失败）交给错误出口，由调用方决定按默认写法还是强制内部错误处理
var Rules = bkerrs.Rules(
	bkerrs.WhenIs(releasestrategy.ErrInvalidBatchTarget, bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("invalid release strategy batch target")),
	bkerrs.WhenIs(releasestrategy.ErrStrategyNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("release strategy not found")),
	bkerrs.WhenIs(batchrelease.ErrRolloutNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("batch release workload not found")),
	bkerrs.WhenIs(batchrelease.ErrRolloutNotInstalled, bkerrs.ErrCodeNotFound,
		i18n.Msg("rollout component is not installed in the cluster")),
	bkerrs.WhenIs(releasestrategy.ErrStrategyNameConflict, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("release strategy name already exists")),
	bkerrs.WhenIs(releasestrategy.ErrBuiltinStrategyReadOnly, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("built-in release strategy cannot be modified or deleted")),
	bkerrs.WhenIs(batchrelease.ErrBatchReleaseInProgress, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("batch release is in progress, complete, skip or roll it back first")),
	bkerrs.WhenIs(batchrelease.ErrWorkloadNotSupported, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("workload does not support batch release")),
	bkerrs.WhenIs(batchrelease.ErrActionNotAllowed, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("batch release action is not allowed in the current state")),
	bkerrs.WhenIs(batchrelease.ErrNoBatchReleaseInProgress, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("no batch release is in progress")),
	bkerrs.WhenIs(
		batchrelease.ErrStrategyChangeNotAllowed,
		bkerrs.ErrCodeInvalidRequest,
		i18n.Msg(
			"previous batch release is not finished, deploy with the same batches or update all instances at once",
		),
	),
	bkerrs.WhenIs(batchrelease.ErrReleaseSwitching, bkerrs.ErrCodeAborted,
		i18n.Msg("batch release is switching to the latest deployment, please try again later")),
	bkerrs.WhenIs(batchrelease.ErrRolloutChanged, bkerrs.ErrCodeAborted,
		i18n.Msg("batch release status has changed, please refresh and try again")),
)
