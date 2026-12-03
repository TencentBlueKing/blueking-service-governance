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
	"context"
	"fmt"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/lock"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// stateLockTimeoutSeconds 需覆盖持锁期间查询与启停平台资源的外部调用耗时
const stateLockTimeoutSeconds = 60

var (
	// ErrStateChanging 空间正在被其他请求启停
	ErrStateChanging = errors.New("workspace state is being changed by another request")
	// ErrWorkspaceNotDisabled 空间未停用，不能单独停用平台资源
	ErrWorkspaceNotDisabled = errors.New("workspace is not disabled")
)

// BkSystemResourcesEnableError 启用空间时有平台资源启用失败，空间保持停用
type BkSystemResourcesEnableError struct {
	// Results 本次全部平台资源的启用结果，包括启用成功的
	Results []BkSystemResourceResult
}

func (e *BkSystemResourcesEnableError) Error() string {
	return fmt.Sprintf("enable BK system resources failed: %d of %d failed", len(e.Failed()), len(e.Results))
}

// Failed 启用失败的结果
func (e *BkSystemResourcesEnableError) Failed() []BkSystemResourceResult {
	return lo.Reject(e.Results, func(r BkSystemResourceResult, _ int) bool { return r.Success })
}

// WorkspaceStateChange 一次工作空间启停的结果
type WorkspaceStateChange struct {
	// Before 变更前的空间
	Before workspace.Workspace
	// After 变更后的空间
	After *workspace.Workspace
	// BkSystemResources 本次一并启停的平台资源结果
	BkSystemResources []BkSystemResourceResult
}

// WorkspaceStateChanger 启停工作空间，并一并启停空间的平台资源。
//
// 每个操作都持有空间启停锁，避免空间状态与平台资源状态被并发修改得不一致
type WorkspaceStateChanger struct {
	db          *mongo.Database
	workspaceID string
}

// NewWorkspaceStateChanger 创建工作空间启停器
func NewWorkspaceStateChanger(db *mongo.Database, workspaceID string) *WorkspaceStateChanger {
	return &WorkspaceStateChanger{db: db, workspaceID: workspaceID}
}

// Disable 停用空间，再停用 systems 指定的平台资源。
//
// 平台资源在空间停用前校验，校验不通过时空间保持原状；空间停用后单个资源停用失败不影响空间。
// 调用方须先确认空间没有活跃部署：部署模块依赖 workspace 包，无法在此检查
func (s *WorkspaceStateChanger) Disable(ctx context.Context, systems []BkSystem) (*WorkspaceStateChange, error) {
	ws, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	var targets []BkSystemResource
	if len(systems) > 0 {
		if targets, err = SelectBkSystemResourcesToDisable(ListBkSystemResources(ctx, ws), systems); err != nil {
			return nil, errors.Wrapf(err, "select BK system resources of workspace %s to disable", ws.ID)
		}
	}
	change := &WorkspaceStateChange{Before: *ws, After: ws}
	if err = s.updateState(ctx, ws, workspace.StateDisabled); err != nil {
		return nil, err
	}
	change.BkSystemResources = UpdateBkSystemResourcesEnabledState(ctx, targets, false)
	return change, nil
}

// Enable 启用空间。
//
// 空间依赖平台资源，从停用恢复时先启用全部已停用的平台资源，
// 任一资源启用失败则空间保持停用，并返回 *BkSystemResourcesEnableError
func (s *WorkspaceStateChanger) Enable(ctx context.Context) (*WorkspaceStateChange, error) {
	ws, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	change := &WorkspaceStateChange{Before: *ws, After: ws}
	if ws.State == workspace.StateDisabled {
		targets := SelectBkSystemResourcesToEnable(ListBkSystemResources(ctx, ws))
		change.BkSystemResources = UpdateBkSystemResourcesEnabledState(ctx, targets, true)
		enableErr := &BkSystemResourcesEnableError{Results: change.BkSystemResources}
		if len(enableErr.Failed()) > 0 {
			return nil, errors.Wrapf(enableErr, "enable workspace %s", ws.ID)
		}
	}
	if err = s.updateState(ctx, ws, workspace.StateReady); err != nil {
		return nil, err
	}
	return change, nil
}

// DisableBkSystemResources 停用已停用空间的平台资源（补停），单个资源停用失败不影响其他资源
func (s *WorkspaceStateChanger) DisableBkSystemResources(
	ctx context.Context, systems []BkSystem,
) ([]BkSystemResourceResult, error) {
	ws, release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	if ws.State != workspace.StateDisabled {
		return nil, errors.Wrapf(ErrWorkspaceNotDisabled, "workspace %s is %s", ws.ID, ws.State)
	}
	targets, err := SelectBkSystemResourcesToDisable(ListBkSystemResources(ctx, ws), systems)
	if err != nil {
		return nil, errors.Wrapf(err, "select BK system resources of workspace %s to disable", ws.ID)
	}
	return UpdateBkSystemResourcesEnabledState(ctx, targets, false), nil
}

// acquire 获取空间启停锁，并在持锁后重新读取空间。
//
// 加锁前读到的空间可能已被并发请求修改，持锁后的判断须基于重新读取的空间
func (s *WorkspaceStateChanger) acquire(ctx context.Context) (ws *workspace.Workspace, release func(), err error) {
	key := fmt.Sprintf("lock:workspace-state:%s", s.workspaceID)
	stateLock, err := lock.NewTenantRedisLock(ctx, key, stateLockTimeoutSeconds)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "build state lock of workspace %s", s.workspaceID)
	}
	if !stateLock.Acquire(ctx) {
		return nil, nil, errors.Wrapf(ErrStateChanging, "workspace %s", s.workspaceID)
	}
	// 请求取消后仍须释放锁，否则锁会残留到超时
	release = func() { stateLock.Release(context.WithoutCancel(ctx)) }

	if ws, err = store.Of(s.db, workspace.Meta).Get(ctx, workspace.ByWorkspaceID(s.workspaceID)); err != nil {
		release()
		return nil, nil, errors.Wrapf(err, "get workspace %s", s.workspaceID)
	}
	return ws, release, nil
}

func (s *WorkspaceStateChanger) updateState(
	ctx context.Context,
	ws *workspace.Workspace,
	state workspace.State,
) error {
	ws.State = state
	ws.Updater = auth.MustGetUser(ctx).ID
	if err := workspace.Update(ctx, store.Of(s.db, workspace.Meta), ws); err != nil {
		return errors.Wrapf(err, "update state of workspace %s to %s", ws.ID, state)
	}
	return nil
}

// SelectBkSystemResourcesToDisable 从平台资源中选出要停用的资源，保持 resources 的顺序。
//
// systems 中的平台未关联或不能启停时返回 ErrBkSystemResourceNotOperable
func SelectBkSystemResourcesToDisable(resources []BkSystemResource, systems []BkSystem) ([]BkSystemResource, error) {
	for _, sys := range systems {
		r, ok := lo.Find(resources, func(r BkSystemResource) bool { return r.System == sys })
		if !ok {
			return nil, errors.Wrapf(ErrBkSystemResourceNotOperable, "workspace has no %s resource", sys)
		}
		if !r.Operable() {
			return nil, errors.Wrapf(ErrBkSystemResourceNotOperable, "%s resource %s: %s", sys, r.ID, r.BlockedReason)
		}
	}
	return lo.Filter(resources, func(r BkSystemResource, _ int) bool { return lo.Contains(systems, r.System) }), nil
}

// SelectBkSystemResourcesToEnable 选出启用空间时需要一并启用的资源：平台支持启停且未确认处于启用中。
//
// 当前用户没有管理权限的已停用资源也会被选出，启用失败后空间保持停用
func SelectBkSystemResourcesToEnable(resources []BkSystemResource) []BkSystemResource {
	return lo.Filter(resources, func(r BkSystemResource, _ int) bool {
		return r.BlockedReason != BkSystemResourceUnsupported && r.State != BkSystemResourceReady
	})
}

// UpdateBkSystemResourcesEnabledState 按顺序启用或停用资源，单个资源失败不影响其他资源
func UpdateBkSystemResourcesEnabledState(
	ctx context.Context, resources []BkSystemResource, enabled bool,
) []BkSystemResourceResult {
	return lo.Map(resources, func(r BkSystemResource, _ int) BkSystemResourceResult {
		return r.updateEnabledState(ctx, enabled)
	})
}
