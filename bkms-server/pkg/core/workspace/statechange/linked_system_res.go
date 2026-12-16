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
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// BkSystem 关联资源所属的蓝鲸平台
type BkSystem string

const (
	// BkSystemBKCI 蓝盾
	BkSystemBKCI BkSystem = "bkci"
	// BkSystemBKMonitor 蓝鲸监控
	BkSystemBKMonitor BkSystem = "bkmonitor"
	// BkSystemBCS 容器服务
	BkSystemBCS BkSystem = "bcs"
)

// LinkedSystemResOrigin 关联资源来源
type LinkedSystemResOrigin string

const (
	// LinkedSystemResCreated 随空间创建
	LinkedSystemResCreated LinkedSystemResOrigin = "created"
	// LinkedSystemResBound 创建空间时绑定的已有资源
	LinkedSystemResBound LinkedSystemResOrigin = "bound"
)

// LinkedSystemResState 关联资源在平台侧的启停状态
type LinkedSystemResState string

const (
	// LinkedSystemResReady 启用中
	LinkedSystemResReady LinkedSystemResState = "Ready"
	// LinkedSystemResDisabled 已停用
	LinkedSystemResDisabled LinkedSystemResState = "Disabled"
	// LinkedSystemResUnknown 查询平台失败，状态未知
	LinkedSystemResUnknown LinkedSystemResState = "Unknown"
)

// LinkedSystemResBlockedReason 关联资源不能由 BKMS 启停的原因
type LinkedSystemResBlockedReason string

const (
	// LinkedSystemResUnsupported 平台不支持 BKMS 启停该资源
	LinkedSystemResUnsupported LinkedSystemResBlockedReason = "unsupported"
	// LinkedSystemResInUse 资源还在被其他未停用的空间使用，不能随本空间停用
	LinkedSystemResInUse LinkedSystemResBlockedReason = "inUse"
)

// LinkedSystemResFailureReason 关联资源启停失败的原因分类，前端据此展示处理建议
type LinkedSystemResFailureReason string

const (
	// LinkedSystemResFailureNotFound 资源在平台已不存在
	LinkedSystemResFailureNotFound LinkedSystemResFailureReason = "notFound"
	// LinkedSystemResFailurePermission 当前用户没有资源的管理权限
	LinkedSystemResFailurePermission LinkedSystemResFailureReason = "permission"
	// LinkedSystemResFailureUnavailable 平台暂时无法响应
	LinkedSystemResFailureUnavailable LinkedSystemResFailureReason = "unavailable"
	// LinkedSystemResFailureUnknown 无法识别的平台错误
	LinkedSystemResFailureUnknown LinkedSystemResFailureReason = "unknown"
)

var (
	// ErrLinkedSystemResNotOperable 请求启停的关联资源不存在或不能由 BKMS 启停
	ErrLinkedSystemResNotOperable = errors.New("linked resource is not operable")
	// ErrLinkedSystemResInUse 请求停用的关联资源还在被其他未停用的空间使用
	ErrLinkedSystemResInUse = errors.New("linked resource is used by other workspaces")
)

// linkedSystemResSharedFields 可能被多个空间绑定的关联资源，在空间记录中对应的字段。
//
// 容器项目 Code 有唯一索引，监控空间与容器项目一一对应，二者不会被多个空间共用，只有蓝盾项目需要检查
var linkedSystemResSharedFields = map[BkSystem]string{
	BkSystemBKCI: "bkSystems.bkCIProjectID",
}

// LinkedSystemRes 工作空间在蓝鲸各平台的资源，如蓝盾项目、监控空间、容器项目
type LinkedSystemRes struct {
	// System 所属平台
	System BkSystem
	// ID 资源在平台的 ID：蓝盾、容器为项目 Code，监控为空间 ID
	ID string
	// Name 资源在平台的名称，查询平台失败时为 ID
	Name string
	// Origin 来源
	Origin LinkedSystemResOrigin
	// State 平台侧启停状态
	State LinkedSystemResState
	// Blocked 不能启停的原因，为 nil 表示可以启停
	Blocked *LinkedSystemResBlock

	platform platformResource
}

// LinkedSystemResBlock 关联资源不能由 BKMS 启停的原因
type LinkedSystemResBlock struct {
	// Reason 原因分类
	Reason LinkedSystemResBlockedReason
	// UsedBy 还在使用该资源的其他未停用空间，仅 Reason 为 LinkedSystemResInUse 时有值
	UsedBy []WorkspaceRef
}

// WorkspaceRef 工作空间的 ID 与展示名称
type WorkspaceRef struct {
	ID          string
	DisplayName string
}

// LinkedSystemResResult 单个关联资源的启停结果
type LinkedSystemResResult struct {
	// System 所属平台
	System BkSystem
	// ID 资源在平台的 ID
	ID string
	// Name 资源在平台的名称
	Name string
	// Success 是否成功
	Success bool
	// Reason 失败原因分类
	Reason LinkedSystemResFailureReason
	// Detail 平台返回的原始错误信息
	Detail string
	// RequestID 平台请求 ID
	RequestID string
}

// linkedSystemResBuilders 按展示顺序列出各关联资源的构造函数，空间未关联该平台时返回 false
var linkedSystemResBuilders = []func(context.Context, workspace.BkSystems) (platformResource, bool){
	newBkciProject,
	newBkmonitorSpace,
	newBcsProject,
}

// platformResource 关联资源在平台侧的对象，以 ctx 中的当前用户身份调用平台接口
type platformResource interface {
	// system 所属平台
	system() BkSystem
	// id 资源在平台的 ID
	id() string
	// blockedReason 平台层面不能由 BKMS 启停的原因，为空表示平台支持
	blockedReason() LinkedSystemResBlockedReason
	// get 查询资源在平台侧的名称与启停状态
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
}

// platformFailure 平台调用失败的归类结果
type platformFailure struct {
	reason    LinkedSystemResFailureReason
	detail    string
	requestID string
}

// Operable 资源是否可以由 BKMS 启停
func (r LinkedSystemRes) Operable() bool {
	return r.Blocked == nil
}

// blockedBy 资源是否因 reason 不能启停
func (r LinkedSystemRes) blockedBy(reason LinkedSystemResBlockedReason) bool {
	return r.Blocked != nil && r.Blocked.Reason == reason
}

// refresh 以 ctx 中的当前用户身份从平台查询资源名称与启停状态
func (r *LinkedSystemRes) refresh(ctx context.Context) error {
	info, err := r.platform.get(ctx)
	if err != nil {
		return err
	}
	r.Name = cmp.Or(info.name, r.Name)
	if info.enabled != nil {
		r.State = lo.Ternary(*info.enabled, LinkedSystemResReady, LinkedSystemResDisabled)
	}
	return nil
}

// updateEnabledState 以 ctx 中的当前用户身份启用或停用资源，失败时由平台对错误归类
func (r LinkedSystemRes) updateEnabledState(ctx context.Context, enabled bool) LinkedSystemResResult {
	result := LinkedSystemResResult{System: r.System, ID: r.ID, Name: r.Name, Success: true}
	if err := r.platform.updateEnabledState(ctx, enabled); err != nil {
		log.Warnf(ctx, "set %s resource %s enabled=%t failed: %v", r.System, r.ID, enabled, err)
		failure := r.platform.classifyError(err)
		result.Success = false
		result.Reason, result.Detail, result.RequestID = failure.reason, failure.detail, failure.requestID
	}
	return result
}

// ListLinkedSystemRes 列出工作空间的关联资源，按蓝盾、监控、容器排序，并以 ctx 中的当前用户身份查询平台侧状态。
// 还被其他未停用空间使用的资源标记为 LinkedSystemResInUse。
//
// 查询平台失败不会报错，对应资源的状态为 LinkedSystemResUnknown
func ListLinkedSystemRes(
	ctx context.Context, db *mongo.Database, ws *workspace.Workspace,
) ([]LinkedSystemRes, error) {
	resources := linkedSystemResOf(ctx, ws)
	if err := markLinkedSystemResInUse(ctx, db, ws.ID, resources); err != nil {
		return nil, err
	}

	var wg sync.WaitGroup
	for i := range resources {
		wg.Go(func() {
			if err := resources[i].refresh(ctx); err != nil {
				log.Warnf(ctx, "query %s resource %s failed: %v", resources[i].System, resources[i].ID, err)
			}
		})
	}
	wg.Wait()
	return resources, nil
}

// markLinkedSystemResInUse 将还被其他空间使用的资源标记为 LinkedSystemResInUse，并记录使用它的空间。
//
// 处理中的空间也在使用资源，因此只排除已停用的空间。平台不支持启停的资源保留原因，不再检查
func markLinkedSystemResInUse(
	ctx context.Context, db *mongo.Database, workspaceID string, resources []LinkedSystemRes,
) error {
	workspaces := store.Of(db, workspace.Meta)
	for i := range resources {
		r := &resources[i]
		field, ok := linkedSystemResSharedFields[r.System]
		if !ok || !r.Operable() {
			continue
		}
		users, err := workspaces.List(ctx,
			store.Where(field, r.ID),
			store.Where("id", bson.M{"$ne": workspaceID}),
			store.Where("state", bson.M{"$ne": workspace.StateDisabled}),
			store.Asc("id"),
		)
		if err != nil {
			return errors.Wrapf(err, "list workspaces using %s resource %s", r.System, r.ID)
		}
		if len(users) == 0 {
			continue
		}
		r.Blocked = &LinkedSystemResBlock{
			Reason: LinkedSystemResInUse,
			UsedBy: lo.Map(users, func(w workspace.Workspace, _ int) WorkspaceRef {
				return WorkspaceRef{ID: w.ID, DisplayName: w.DisplayName}
			}),
		}
	}
	return nil
}

// linkedSystemResOf 根据空间记录的平台项目生成关联资源，名称暂为资源 ID，平台侧状态待查询
func linkedSystemResOf(ctx context.Context, ws *workspace.Workspace) []LinkedSystemRes {
	var resources []LinkedSystemRes
	for _, newPlatformResource := range linkedSystemResBuilders {
		p, ok := newPlatformResource(ctx, ws.BkSystems)
		if !ok {
			continue
		}
		r := LinkedSystemRes{
			System:   p.system(),
			ID:       p.id(),
			Name:     p.id(),
			Origin:   linkedSystemResOriginOf(ws.BkSystems, p.system()),
			State:    LinkedSystemResUnknown,
			platform: p,
		}
		if reason := p.blockedReason(); reason != "" {
			r.Blocked = &LinkedSystemResBlock{Reason: reason}
		}
		resources = append(resources, r)
	}
	return resources
}

// linkedSystemResOriginOf 关联资源的来源，即创建空间时是绑定已有资源还是随空间新建。
//
//   - 蓝盾项目：取 IsBoundExistedBKCIProject。
//   - 容器项目：取 IsBoundExistedBCSProject。未开启独立 BCS 项目时容器项目复用蓝盾项目，该字段与蓝盾一致；
//     开启时蓝盾项目总是新建，容器项目可能绑定已有项目，两者可能不同。
//   - 监控空间：与容器项目一一对应（按容器项目 Code 定位），来源随容器项目，不随蓝盾项目。
//
// 该字段上线前创建的空间由迁移 000035 按 IsBoundExistedBKCIProject 回填
func linkedSystemResOriginOf(sys workspace.BkSystems, system BkSystem) LinkedSystemResOrigin {
	bound := lo.Ternary(system == BkSystemBKCI, sys.IsBoundExistedBKCIProject, sys.IsBoundExistedBCSProject)
	return lo.Ternary(bound, LinkedSystemResBound, LinkedSystemResCreated)
}
