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
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
)

// -----------------------------------------------------------------------------
// ListWorkspaceLinkedResources
// -----------------------------------------------------------------------------

// ListWorkspaceLinkedResourcesOutput is the JSON response for listing workspace linked resources.
type ListWorkspaceLinkedResourcesOutput struct {
	Data []LinkedResourceOutputObj `json:"data"`
}

// LinkedResourceOutputObj is the JSON representation of a workspace linked resource.
type LinkedResourceOutputObj struct {
	// 所属平台，可选值：bkci（蓝盾项目）、bkmonitor（监控空间）、bcs（容器服务项目）
	System string `json:"system"`
	// 资源在平台的 ID：蓝盾、容器为项目 Code，监控为空间 ID
	ID string `json:"id"`
	// 资源在平台的名称，查询平台失败时为资源 ID
	Name string `json:"name"`
	// 来源，可选值：created（随空间创建）、bound（绑定的已有资源）
	Origin string `json:"origin"`
	// 平台侧状态，可选值：Ready（启用中）、Disabled（已停用）、Unknown（查询平台失败）
	State string `json:"state"`
	// 不能启停的原因，为空表示可以启停。可选值：unsupported（平台不支持）、noPermission（没有资源管理权限）
	BlockedReason string `json:"blockedReason"`
}

// NewLinkedResourceOutputObjs converts linked resources to output objects.
func NewLinkedResourceOutputObjs(resources []statechange.LinkedResource) []LinkedResourceOutputObj {
	return lo.Map(resources, func(r statechange.LinkedResource, _ int) LinkedResourceOutputObj {
		return LinkedResourceOutputObj{
			System:        string(r.System),
			ID:            r.ID,
			Name:          r.Name,
			Origin:        string(r.Origin),
			State:         string(r.State),
			BlockedReason: string(r.BlockedReason),
		}
	})
}

// -----------------------------------------------------------------------------
// DisableWorkspaceLinkedResources
// -----------------------------------------------------------------------------

// DisableWorkspaceLinkedResourcesInput is the JSON body for disabling linked resources of a disabled workspace.
type DisableWorkspaceLinkedResourcesInput struct {
	// 要停用的关联资源所属平台，可选值：bkci、bkmonitor
	LinkedResources []string `json:"linkedResources" binding:"required,min=1,unique,dive,oneof=bkci bkmonitor"`
}

// DisableWorkspaceLinkedResourcesOutput is the JSON response for disabling linked resources.
type DisableWorkspaceLinkedResourcesOutput struct {
	Data *DisableWorkspaceLinkedResourcesOutputObj `json:"data"`
}

// DisableWorkspaceLinkedResourcesOutputObj is the result of disabling linked resources.
type DisableWorkspaceLinkedResourcesOutputObj struct {
	// 关联资源停用结果
	LinkedResources []LinkedResourceResultOutputObj `json:"linkedResources"`
}

// -----------------------------------------------------------------------------
// 关联资源启停结果
// -----------------------------------------------------------------------------

// LinkedResourceResultOutputObj is the result of enabling or disabling a linked resource.
type LinkedResourceResultOutputObj struct {
	// 所属平台
	System string `json:"system"`
	// 资源在平台的 ID
	ID string `json:"id"`
	// 资源在平台的名称
	Name string `json:"name"`
	// 是否成功
	Success bool `json:"success"`
	// 失败原因，可选值：notFound、permission、unavailable、unknown；成功时为空
	Reason string `json:"reason"`
	// 平台返回的原始错误信息，仅用于排查
	Detail string `json:"detail"`
	// 平台请求 ID
	RequestID string `json:"requestID"`
}

// NewLinkedResourceResultOutputObjs converts linked resource results to output objects.
func NewLinkedResourceResultOutputObjs(results []statechange.LinkedResourceResult) []LinkedResourceResultOutputObj {
	return lo.Map(results, func(r statechange.LinkedResourceResult, _ int) LinkedResourceResultOutputObj {
		return LinkedResourceResultOutputObj{
			System:    string(r.System),
			ID:        r.ID,
			Name:      r.Name,
			Success:   r.Success,
			Reason:    string(r.Reason),
			Detail:    r.Detail,
			RequestID: r.RequestID,
		}
	})
}

// ToLinkedSystems converts platform names in request bodies to linked systems.
func ToLinkedSystems(systems []string) []statechange.LinkedSystem {
	return lo.Map(systems, func(s string, _ int) statechange.LinkedSystem { return statechange.LinkedSystem(s) })
}
