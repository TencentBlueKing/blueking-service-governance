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

// BkSystem 平台资源所属的蓝鲸平台
type BkSystem string

const (
	// BkSystemBKCI 蓝盾
	BkSystemBKCI BkSystem = "bkci"
	// BkSystemBKMonitor 蓝鲸监控
	BkSystemBKMonitor BkSystem = "bkmonitor"
	// BkSystemBCS 容器服务
	BkSystemBCS BkSystem = "bcs"
)

// BkSystemResourceOrigin 平台资源来源
type BkSystemResourceOrigin string

const (
	// BkSystemResourceCreated 随空间创建
	BkSystemResourceCreated BkSystemResourceOrigin = "created"
	// BkSystemResourceBound 创建空间时绑定的已有资源
	BkSystemResourceBound BkSystemResourceOrigin = "bound"
)

// BkSystemResourceState 平台资源在平台侧的启停状态
type BkSystemResourceState string

const (
	// BkSystemResourceReady 启用中
	BkSystemResourceReady BkSystemResourceState = "Ready"
	// BkSystemResourceDisabled 已停用
	BkSystemResourceDisabled BkSystemResourceState = "Disabled"
	// BkSystemResourceUnknown 查询平台失败，状态未知
	BkSystemResourceUnknown BkSystemResourceState = "Unknown"
)

// BkSystemResourceBlockedReason 平台资源不能由 BKMS 启停的原因
type BkSystemResourceBlockedReason string

const (
	// BkSystemResourceUnsupported 平台不支持 BKMS 启停该资源
	BkSystemResourceUnsupported BkSystemResourceBlockedReason = "unsupported"
	// BkSystemResourceNoPermission 当前用户没有该资源的管理权限
	BkSystemResourceNoPermission BkSystemResourceBlockedReason = "noPermission"
)

// BkSystemResourceFailureReason 平台资源启停失败的原因分类，前端据此展示处理建议
type BkSystemResourceFailureReason string

const (
	// BkSystemResourceFailureNotFound 资源在平台已不存在
	BkSystemResourceFailureNotFound BkSystemResourceFailureReason = "notFound"
	// BkSystemResourceFailurePermission 当前用户没有资源的管理权限
	BkSystemResourceFailurePermission BkSystemResourceFailureReason = "permission"
	// BkSystemResourceFailureUnavailable 平台暂时无法响应
	BkSystemResourceFailureUnavailable BkSystemResourceFailureReason = "unavailable"
	// BkSystemResourceFailureUnknown 无法识别的平台错误
	BkSystemResourceFailureUnknown BkSystemResourceFailureReason = "unknown"
)

// ErrBkSystemResourceNotOperable 请求启停的平台资源不存在或不能由 BKMS 启停
var ErrBkSystemResourceNotOperable = errors.New("BK system resource is not operable")

// BkSystemResource 工作空间在蓝鲸各平台的资源，如蓝盾项目、监控空间、容器项目
type BkSystemResource struct {
	// System 所属平台
	System BkSystem
	// ID 资源在平台的 ID：蓝盾、容器为项目 Code，监控为空间 ID
	ID string
	// Name 资源在平台的名称，查询平台失败时为 ID
	Name string
	// Origin 来源
	Origin BkSystemResourceOrigin
	// State 平台侧启停状态
	State BkSystemResourceState
	// BlockedReason 不能启停的原因，为空表示可以启停
	BlockedReason BkSystemResourceBlockedReason

	platform platformResource
}

// BkSystemResourceResult 单个平台资源的启停结果
type BkSystemResourceResult struct {
	// System 所属平台
	System BkSystem
	// ID 资源在平台的 ID
	ID string
	// Name 资源在平台的名称
	Name string
	// Success 是否成功
	Success bool
	// Reason 失败原因分类
	Reason BkSystemResourceFailureReason
	// Detail 平台返回的原始错误信息
	Detail string
	// RequestID 平台请求 ID
	RequestID string
}

// bkSystemResourceBuilders 按展示顺序列出各平台资源的构造函数，空间未关联该平台时返回 false
var bkSystemResourceBuilders = []func(workspace.BkSystems) (platformResource, bool){
	newBkciProject,
	newBkmonitorSpace,
	newBcsProject,
}

// platformResource 平台资源在平台侧的对象，以 ctx 中的当前用户身份调用平台接口
type platformResource interface {
	// system 所属平台
	system() BkSystem
	// id 资源在平台的 ID
	id() string
	// blockedReason 平台层面不能由 BKMS 启停的原因，为空表示平台支持
	blockedReason() BkSystemResourceBlockedReason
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
	reason    BkSystemResourceFailureReason
	detail    string
	requestID string
}

// ListBkSystemResources 列出工作空间的平台资源，按蓝盾、监控、容器排序，并以 ctx 中的当前用户身份查询平台侧状态。
//
// 查询平台失败不会报错，对应资源的状态为 BkSystemResourceUnknown
func ListBkSystemResources(ctx context.Context, ws *workspace.Workspace) []BkSystemResource {
	resources := bkSystemResourcesOf(ws)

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

// bkSystemResourcesOf 根据空间记录的平台项目生成平台资源，名称暂为资源 ID，平台侧状态待查询
func bkSystemResourcesOf(ws *workspace.Workspace) []BkSystemResource {
	var resources []BkSystemResource
	for _, newPlatformResource := range bkSystemResourceBuilders {
		p, ok := newPlatformResource(ws.BkSystems)
		if !ok {
			continue
		}
		resources = append(resources, BkSystemResource{
			System:        p.system(),
			ID:            p.id(),
			Name:          p.id(),
			Origin:        bkSystemResourceOriginOf(ws.BkSystems, p.system()),
			State:         BkSystemResourceUnknown,
			BlockedReason: p.blockedReason(),
			platform:      p,
		})
	}
	return resources
}

// Operable 资源是否可以由 BKMS 启停
func (r BkSystemResource) Operable() bool {
	return r.BlockedReason == ""
}

// refresh 以 ctx 中的当前用户身份从平台查询资源名称、启停状态与管理权限
func (r *BkSystemResource) refresh(ctx context.Context) error {
	info, err := r.platform.get(ctx)
	if err != nil {
		return err
	}
	r.Name = cmp.Or(info.name, r.Name)
	if info.enabled != nil {
		r.State = lo.Ternary(*info.enabled, BkSystemResourceReady, BkSystemResourceDisabled)
	}
	if info.noManagePerm && r.BlockedReason == "" {
		r.BlockedReason = BkSystemResourceNoPermission
	}
	return nil
}

// updateEnabledState 以 ctx 中的当前用户身份启用或停用资源，失败时由平台对错误归类
func (r BkSystemResource) updateEnabledState(ctx context.Context, enabled bool) BkSystemResourceResult {
	result := BkSystemResourceResult{System: r.System, ID: r.ID, Name: r.Name, Success: true}
	if err := r.platform.updateEnabledState(ctx, enabled); err != nil {
		log.Warnf(ctx, "set %s resource %s enabled=%t failed: %v", r.System, r.ID, enabled, err)
		failure := r.platform.classifyError(err)
		result.Success = false
		result.Reason, result.Detail, result.RequestID = failure.reason, failure.detail, failure.requestID
	}
	return result
}

// bkSystemResourceOriginOf 平台资源的来源，即创建空间时是绑定已有资源还是随空间新建。
//
//   - 蓝盾项目：取 IsBoundExistedBKCIProject。
//   - 容器项目：取 IsBoundExistedBCSProject。未开启独立 BCS 项目时容器项目复用蓝盾项目，该字段与蓝盾一致；
//     开启时蓝盾项目总是新建，容器项目可能绑定已有项目，两者可能不同。
//   - 监控空间：与容器项目一一对应（按容器项目 Code 定位），来源随容器项目，不随蓝盾项目。
//
// 该字段上线前创建的空间没有 IsBoundExistedBCSProject，容器项目与监控空间一律视为新建
func bkSystemResourceOriginOf(sys workspace.BkSystems, system BkSystem) BkSystemResourceOrigin {
	bound := lo.Ternary(system == BkSystemBKCI, sys.IsBoundExistedBKCIProject, sys.IsBoundExistedBCSProject)
	return lo.Ternary(bound, BkSystemResourceBound, BkSystemResourceCreated)
}
