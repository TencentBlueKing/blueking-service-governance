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

package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// ListTkeRouteEniRules lists workspace tke-route-eni initialization rules.
//
//	@ID			ListWorkspaceAppSpecTkeRouteEniRules
//	@Summary	查询工作空间网络接入默认配置规则
//	@Tags		app-spec
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.ListTkeRouteEniRulesOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/app-spec/tke-route-eni [get]
func (h *Handler) ListTkeRouteEniRules(c *gin.Context) {
	listRules(h, c, appspec.AppSpecSectionTkeRouteEni, (*serializer.TkeRouteEniRuleOutputObj).FromModel)
}

// CreateTkeRouteEniRule creates a workspace tke-route-eni initialization rule.
//
//	@ID			CreateWorkspaceAppSpecTkeRouteEniRule
//	@Summary	新增工作空间网络接入默认配置规则
//	@Tags		app-spec
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string							true	"工作空间 ID"
//	@Param		body		body		serializer.TkeRouteEniRuleInput	true	"网络接入默认配置规则"
//	@Success	200			{object}	serializer.TkeRouteEniRuleOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/app-spec/tke-route-eni [post]
func (h *Handler) CreateTkeRouteEniRule(c *gin.Context) {
	createRule(
		h,
		c,
		appspec.AppSpecSectionTkeRouteEni,
		serializer.TkeRouteEniRuleInput.ToModel,
		(*serializer.TkeRouteEniRuleOutputObj).FromModel,
	)
}

// UpdateTkeRouteEniRule replaces a workspace tke-route-eni initialization rule.
//
//	@ID			UpdateWorkspaceAppSpecTkeRouteEniRule
//	@Summary	编辑工作空间网络接入默认配置规则
//	@Tags		app-spec
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string							true	"工作空间 ID"
//	@Param		ruleID		path		string							true	"规则 ID"
//	@Param		body		body		serializer.TkeRouteEniRuleInput	true	"网络接入默认配置规则"
//	@Success	200			{object}	serializer.TkeRouteEniRuleOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/app-spec/tke-route-eni/{ruleID} [put]
func (h *Handler) UpdateTkeRouteEniRule(c *gin.Context) {
	updateRule(
		h,
		c,
		appspec.AppSpecSectionTkeRouteEni,
		serializer.TkeRouteEniRuleInput.ToModel,
		(*serializer.TkeRouteEniRuleOutputObj).FromModel,
	)
}

// DeleteTkeRouteEniRule deletes a workspace tke-route-eni initialization rule.
//
//	@ID			DeleteWorkspaceAppSpecTkeRouteEniRule
//	@Summary	删除工作空间网络接入默认配置规则
//	@Tags		app-spec
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Param		ruleID		path		string	true	"规则 ID"
//	@Success	200			{object}	serializer.EmptyOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/app-spec/tke-route-eni/{ruleID} [delete]
func (h *Handler) DeleteTkeRouteEniRule(c *gin.Context) {
	deleteRule(h, c, appspec.AppSpecSectionTkeRouteEni)
}
