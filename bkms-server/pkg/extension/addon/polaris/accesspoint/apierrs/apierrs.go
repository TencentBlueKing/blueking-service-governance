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

// Package apierrs 把北极星接入点的领域错误映射为 API 错误的规则，供接入点与环境等 handler 共用
package apierrs

import (
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
)

// Rules 接入点相关的业务错误：按错误类型选择错误码，前端需要识别的错误附带对应的详情码
// （错误实现了 extrasCarrier 时一并附带 extras）；其余错误交给错误出口处理
var Rules = bkerrs.Rules(
	bkerrs.WhenIs(accesspoint.ErrAccessPointNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("polaris access point not found")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointNameExists, bkerrs.ErrCodeAlreadyExists,
		i18n.Msg("polaris access point name already exists")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointConflict, bkerrs.ErrCodeAborted,
		i18n.Msg("polaris access point was modified concurrently, please reload and retry")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointInvalid, bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("invalid polaris access point")),
	bkerrs.WhenIs(accesspoint.ErrConnectivityFailed, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris access point connectivity test failed")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointUnreachable, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("polaris access point is unreachable")),
	bkerrs.WhenIs(accesspoint.ErrClusterNotBound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("cluster is not bound to any polaris access point")),
	bkerrs.WhenIs(accesspoint.ErrAccessPointMismatch, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("cluster resolves to a polaris access point different from the polaris configs")),
	whenIsWithDetail(accesspoint.ErrAccessPointInUse, bkerrs.ErrDetailCodePolarisAccessPointInUse,
		i18n.Msg("polaris access point is still in use")),
	whenIsWithDetail(accesspoint.ErrClusterInUse, bkerrs.ErrDetailCodePolarisClusterInUse,
		i18n.Msg("cluster is used by polaris configs")),
)

// extrasCarrier 需要在错误详情中附带 extras 的领域错误
type extrasCarrier interface {
	Extras() map[string]string
}

// whenIsWithDetail 错误链上存在 target 时返回 INVALID_REQUEST 并附带详情码，供前端识别后展示占用情况
func whenIsWithDetail(target error, detail bkerrs.ErrDetailCode, msg string) bkerrs.Rule {
	return bkerrs.WhenIsFunc(target, func(err error) *bkerrs.Error {
		wrapped := bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest, msg)
		opts := []bkerrs.Option{bkerrs.WithSystem(bkerrs.SystemName), bkerrs.WithModule("polaris")}
		var carrier extrasCarrier
		if errors.As(err, &carrier) {
			opts = append(opts, bkerrs.WithExtras(carrier.Extras()))
		}
		return wrapped.SetDetails(bkerrs.NewDetail(detail, wrapped.Error(), opts...))
	})
}
