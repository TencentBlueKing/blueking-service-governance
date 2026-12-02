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

package statechange

import (
	"cmp"
	"context"
	"sync"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
)

// LinkedSystem 关联资源所属平台
type LinkedSystem string

const (
	// LinkedSystemBKCI 蓝盾
	LinkedSystemBKCI LinkedSystem = "bkci"
	// LinkedSystemBKMonitor 蓝鲸监控
	LinkedSystemBKMonitor LinkedSystem = "bkmonitor"
	// LinkedSystemBCS 容器服务
	LinkedSystemBCS LinkedSystem = "bcs"
)

// LinkedResourceOrigin 关联资源来源
type LinkedResourceOrigin string

const (
	// LinkedResourceCreated 随空间创建
	LinkedResourceCreated LinkedResourceOrigin = "created"
	// LinkedResourceBound 创建空间时绑定的已有资源
	LinkedResourceBound LinkedResourceOrigin = "bound"
)

// LinkedResourceState 关联资源在平台侧的启停状态
type LinkedResourceState string

const (
	// LinkedResourceReady 启用中
	LinkedResourceReady LinkedResourceState = "Ready"
	// LinkedResourceDisabled 已停用
	LinkedResourceDisabled LinkedResourceState = "Disabled"
	// LinkedResourceUnknown 查询平台失败，状态未知
	LinkedResourceUnknown LinkedResourceState = "Unknown"
)

// LinkedResourceBlockedReason 关联资源不能由 BKMS 启停的原因
type LinkedResourceBlockedReason string

const (
	// LinkedResourceUnsupported 平台不支持 BKMS 启停该资源
	LinkedResourceUnsupported LinkedResourceBlockedReason = "unsupported"
	// LinkedResourceNoPermission 当前用户没有该资源的管理权限
	LinkedResourceNoPermission LinkedResourceBlockedReason = "noPermission"
)

// LinkedResourceFailureReason 关联资源启停失败的原因分类，前端据此展示处理建议
type LinkedResourceFailureReason string

const (
	// LinkedResourceFailureNotFound 资源在平台已不存在
	LinkedResourceFailureNotFound LinkedResourceFailureReason = "notFound"
	// LinkedResourceFailurePermission 当前用户没有资源的管理权限
	LinkedResourceFailurePermission LinkedResourceFailureReason = "permission"
	// LinkedResourceFailureUnavailable 平台暂时无法响应
	LinkedResourceFailureUnavailable LinkedResourceFailureReason = "unavailable"
	// LinkedResourceFailureUnknown 无法识别的平台错误
	LinkedResourceFailureUnknown LinkedResourceFailureReason = "unknown"
)

// ErrLinkedResourceNotOperable 请求启停的关联资源不存在或不能由 BKMS 启停
var ErrLinkedResourceNotOperable = errors.New("linked resource is not operable")

// LinkedResource 工作空间在其他平台关联的资源，如蓝盾项目、监控空间、容器项目
type LinkedResource struct {
	// System 所属平台
	System LinkedSystem
	// ID 资源在平台的 ID：蓝盾、容器为项目 Code，监控为空间 ID
	ID string
	// Name 资源在平台的名称，查询平台失败时为 ID
	Name string
	// Origin 来源
	Origin LinkedResourceOrigin
	// State 平台侧启停状态
	State LinkedResourceState
	// BlockedReason 不能启停的原因，为空表示可以启停
	BlockedReason LinkedResourceBlockedReason

	platform platformResource
}

// LinkedResourceResult 单个关联资源的启停结果
type LinkedResourceResult struct {
	// System 所属平台
	System LinkedSystem
	// ID 资源在平台的 ID
	ID string
	// Name 资源在平台的名称
	Name string
	// Success 是否成功
	Success bool
	// Reason 失败原因分类
	Reason LinkedResourceFailureReason
	// Detail 平台返回的原始错误信息
	Detail string
	// RequestID 平台请求 ID
	RequestID string
}

// linkedPlatforms 按展示顺序列出各平台关联资源的构造函数，空间未关联该平台时返回 false
var linkedPlatforms = []func(workspace.BkSystems) (platformResource, bool){
	newBkciProject,
	newBkmonitorSpace,
	newBcsProject,
}

// platformResource 关联资源在平台侧的对象，以 ctx 中的当前用户身份调用平台接口
type platformResource interface {
	// system 所属平台
	system() LinkedSystem
	// id 资源在平台的 ID
	id() string
	// blockedReason 平台层面不能由 BKMS 启停的原因，为空表示平台支持
	blockedReason() LinkedResourceBlockedReason
	// get 查询资源在平台侧的名称、启停状态与当前用户的管理权限
	get(ctx context.Context) (platformResourceInfo, error)
	// updateEnabledState 启用或停用资源
	updateEnabledState(ctx context.Context, enabled bool) error
	// classifyError 将 updateEnabledState 返回的错误归类，并取出平台原始错误信息与请求 ID
	classifyError(err error) platformFailure
}

// platformResourceInfo 平台返回的资源信息
type platformResourceInfo struct {
	name string
	// enabled 为 nil 表示平台没有返回启停状态
	enabled *bool
	// noManagePerm 当前用户没有资源的管理权限
	noManagePerm bool
}

// platformFailure 平台调用失败的归类结果
type platformFailure struct {
	reason    LinkedResourceFailureReason
	detail    string
	requestID string
}

// ListLinkedResources 列出工作空间的关联资源，按蓝盾、监控、容器排序，并以 ctx 中的当前用户身份查询平台侧状态。
//
// 查询平台失败不会报错，对应资源的状态为 LinkedResourceUnknown
func ListLinkedResources(ctx context.Context, ws *workspace.Workspace) []LinkedResource {
	resources := linkedResourcesOf(ws)

	var wg sync.WaitGroup
	for i := range resources {
		wg.Go(func() {
			if err := resources[i].refresh(ctx); err != nil {
				log.Warnf(ctx, "query %s resource %s failed: %v", resources[i].System, resources[i].ID, err)
			}
		})
	}
	wg.Wait()
	return resources
}

// linkedResourcesOf 根据空间记录的平台项目生成关联资源，名称暂为资源 ID，平台侧状态待查询
func linkedResourcesOf(ws *workspace.Workspace) []LinkedResource {
	// TODO: 独立 BCS 模式下绑定已有 BCS 项目时 IsBoundExistedBKCIProject 为 false，BCS 项目会被标记为新建，
	// 需持久化 BCS 项目的来源后按平台分别判断
	origin := lo.Ternary(ws.BkSystems.IsBoundExistedBKCIProject, LinkedResourceBound, LinkedResourceCreated)

	var resources []LinkedResource
	for _, newPlatformResource := range linkedPlatforms {
		p, ok := newPlatformResource(ws.BkSystems)
		if !ok {
			continue
		}
		resources = append(resources, LinkedResource{
			System:        p.system(),
			ID:            p.id(),
			Name:          p.id(),
			Origin:        origin,
			State:         LinkedResourceUnknown,
			BlockedReason: p.blockedReason(),
			platform:      p,
		})
	}
	return resources
}

// Operable 资源是否可以由 BKMS 启停
func (r LinkedResource) Operable() bool {
	return r.BlockedReason == ""
}

// refresh 以 ctx 中的当前用户身份从平台查询资源名称、启停状态与管理权限
func (r *LinkedResource) refresh(ctx context.Context) error {
	info, err := r.platform.get(ctx)
	if err != nil {
		return err
	}
	r.Name = cmp.Or(info.name, r.Name)
	if info.enabled != nil {
		r.State = lo.Ternary(*info.enabled, LinkedResourceReady, LinkedResourceDisabled)
	}
	if info.noManagePerm && r.BlockedReason == "" {
		r.BlockedReason = LinkedResourceNoPermission
	}
	return nil
}

// updateEnabledState 以 ctx 中的当前用户身份启用或停用资源，失败时由平台对错误归类
func (r LinkedResource) updateEnabledState(ctx context.Context, enabled bool) LinkedResourceResult {
	result := LinkedResourceResult{System: r.System, ID: r.ID, Name: r.Name, Success: true}
	if err := r.platform.updateEnabledState(ctx, enabled); err != nil {
		log.Warnf(ctx, "set %s resource %s enabled=%t failed: %v", r.System, r.ID, enabled, err)
		failure := r.platform.classifyError(err)
		result.Success = false
		result.Reason, result.Detail, result.RequestID = failure.reason, failure.detail, failure.requestID
	}
	return result
}
