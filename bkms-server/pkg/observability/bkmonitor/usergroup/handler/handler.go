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

// Package handler 提供蓝鲸监控告警组相关的 HTTP 接口处理逻辑，
// 负责参数校验、调用 usergroup service 以及将底层错误转换为统一的 bkerrs 错误码
package handler

import (
	"github.com/go-playground/validator/v10"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmusergroup "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor/usergroup"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

// Handler handles user group HTTP requests.
type Handler struct {
	registry *storereg.Registry
	service  *bkmusergroup.Service
}

// New creates a user group HTTP handler.
func New(registry *storereg.Registry, service *bkmusergroup.Service) *Handler {
	return &Handler{registry: registry, service: service}
}

func (h *Handler) wrapServiceError(err error, action string) error {
	return bkerrs.Match(bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, action), serviceErrRules)
}

var serviceErrRules = bkerrs.Rules(
	bkerrs.WhenIs(
		bkmusergroup.ErrUserGroupNotInWorkspace,
		bkerrs.ErrCodeNotFound,
		i18n.Msg("user group not found in the workspace"),
	),
	bkerrs.WhenAs(func(err error, _ validator.ValidationErrors) *bkerrs.Error {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid user group input"))
	}),
)
