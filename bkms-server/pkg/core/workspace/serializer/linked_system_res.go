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
// ListWorkspaceLinkedSystemRes
// -----------------------------------------------------------------------------

// ListWorkspaceLinkedSystemResOutput is the JSON response for listing workspace linked resources.
type ListWorkspaceLinkedSystemResOutput struct {
	Data []LinkedSystemResOutputObj `json:"data"`
}

// LinkedSystemResOutputObj is the JSON representation of a workspace linked resource.
type LinkedSystemResOutputObj struct {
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
	// 不能启停的原因，为 null 表示可以启停
	Blocked *LinkedSystemResBlockOutputObj `json:"blocked"`
}

// LinkedSystemResBlockOutputObj is the reason why a linked resource can not be enabled or disabled.
type LinkedSystemResBlockOutputObj struct {
	// 原因分类，可选值：unsupported（平台不支持）、inUse（还被其他未停用的空间使用）
	Reason string `json:"reason"`
	// 还在使用该资源的其他未停用空间，仅 reason 为 inUse 时非空
	UsedByWorkspaces []WorkspaceRefOutputObj `json:"usedByWorkspaces"`
}

// WorkspaceRefOutputObj is the JSON representation of a workspace that uses a linked resource.
type WorkspaceRefOutputObj struct {
	// 空间 ID
	ID string `json:"id"`
	// 空间名称
	DisplayName string `json:"displayName"`
}

// NewLinkedSystemResOutputObjs converts linked resources to output objects.
func NewLinkedSystemResOutputObjs(resources []statechange.LinkedSystemRes) []LinkedSystemResOutputObj {
	return lo.Map(resources, func(r statechange.LinkedSystemRes, _ int) LinkedSystemResOutputObj {
		return LinkedSystemResOutputObj{
			System:  string(r.System),
			ID:      r.ID,
			Name:    r.Name,
			Origin:  string(r.Origin),
			State:   string(r.State),
			Blocked: newLinkedSystemResBlockOutputObj(r.Blocked),
		}
	})
}

func newLinkedSystemResBlockOutputObj(b *statechange.LinkedSystemResBlock) *LinkedSystemResBlockOutputObj {
	if b == nil {
		return nil
	}
	return &LinkedSystemResBlockOutputObj{
		Reason: string(b.Reason),
		UsedByWorkspaces: lo.Map(b.UsedBy, func(w statechange.WorkspaceRef, _ int) WorkspaceRefOutputObj {
			return WorkspaceRefOutputObj{ID: w.ID, DisplayName: w.DisplayName}
		}),
	}
}

// -----------------------------------------------------------------------------
// DisableWorkspaceLinkedSystemRes
// -----------------------------------------------------------------------------

// DisableWorkspaceLinkedSystemResInput is the JSON body for disabling linked resources of a disabled workspace.
type DisableWorkspaceLinkedSystemResInput struct {
	// 要停用的关联资源所属平台，可选值：bkci、bkmonitor
	LinkedSystemRes []statechange.BkSystem `json:"linkedSystemResources" binding:"required,min=1,unique,dive,oneof=bkci bkmonitor" swaggertype:"array,string"`
}

// DisableWorkspaceLinkedSystemResOutput is the JSON response for disabling linked resources.
type DisableWorkspaceLinkedSystemResOutput struct {
	Data *DisableWorkspaceLinkedSystemResOutputObj `json:"data"`
}

// DisableWorkspaceLinkedSystemResOutputObj is the result of disabling linked resources.
type DisableWorkspaceLinkedSystemResOutputObj struct {
	// 关联资源停用结果
	LinkedSystemRes []LinkedSystemResResultOutputObj `json:"linkedSystemResources"`
}

// -----------------------------------------------------------------------------
// 关联资源启停结果
// -----------------------------------------------------------------------------

// LinkedSystemResResultOutputObj is the result of enabling or disabling a linked resource.
type LinkedSystemResResultOutputObj struct {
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

// NewLinkedSystemResResultOutputObjs converts linked resource results to output objects.
func NewLinkedSystemResResultOutputObjs(
	results []statechange.LinkedSystemResResult,
) []LinkedSystemResResultOutputObj {
	return lo.Map(results, func(r statechange.LinkedSystemResResult, _ int) LinkedSystemResResultOutputObj {
		return LinkedSystemResResultOutputObj{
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
