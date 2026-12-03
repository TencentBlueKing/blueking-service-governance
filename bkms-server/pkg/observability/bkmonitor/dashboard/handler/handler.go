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

// Package handler 提供应用仪表盘绑定相关的 HTTP 接口处理逻辑。
package handler

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	bkmdashboard "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor/dashboard"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// Handler handles app dashboard binding HTTP requests.
type Handler struct {
	registry *storereg.Registry
	service  *bkmdashboard.Service
}

// New creates an app dashboard binding HTTP handler.
func New(registry *storereg.Registry, service *bkmdashboard.Service) *Handler {
	return &Handler{registry: registry, service: service}
}

func (h *Handler) workspaces() *workspace.WorkspaceStore {
	return store.Of(h.registry.DB, workspace.Meta)
}

// dashboardRules 把应用仪表盘的业务错误映射为接口错误，其他错误由错误出口处理。
var dashboardRules = bkerrs.Rules(
	bkerrs.WhenIs(bkmdashboard.ErrDashboardNotExist, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("dashboard does not exist")),
	bkerrs.WhenIs(bkmdashboard.ErrDuplicate, bkerrs.ErrCodeAlreadyExists,
		i18n.Msg("dashboard is already bound to the app")),
	bkerrs.WhenIs(bkmdashboard.ErrNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("app dashboard binding not found")),
)
