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

package workspace

import (
	"context"
	"fmt"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/customrole"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	bkmmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// maxWaitDuration 等待 BKM Project 就绪的最长时间, 自 workspace 创建起算
const maxWaitDuration = 10 * time.Minute

// ErrBKMSpaceNotReady 监控空间尚未创建或查询不到，可按固定间隔重试等待就绪
var ErrBKMSpaceNotReady = errors.New("bkmonitor space is not ready")

// initHandler 工作空间初始化任务处理函数
//
// 1. 检查工作空间对应的蓝鲸监控项目是否就绪，未就绪则通过 ErrFixedRetry 等待下次重试
// 2. 如果就绪，给空间角色加上对应监控/日志项目的权限
// 3. 将蓝鲸监控项目 ID 写入 workspace, 并将空间状态调整为就绪
// 4. 给空间下的所有环境添加 APM 相关环境变量
func initHandler(ctx context.Context, args InitializationArgs) error {
	log.Infof(ctx, "polling workspace status for workspace %s", args.WorkspaceID)

	workspaceStore := store.Of(database.DB(), workspace.Meta)
	ws, err := workspaceStore.Get(ctx, workspace.ByWorkspaceID(args.WorkspaceID))
	if err != nil {
		return errors.Wrapf(err, "get workspace %s", args.WorkspaceID)
	}
	// 检查 BKM 项目是否就绪
	bkmProject, err := GetBKMSpace(ctx, ws)
	if err != nil {
		// 客户端创建、配置类错误不可重试，直接失败以免拖成 Timeout
		if !errors.Is(err, ErrBKMSpaceNotReady) {
			return err
		}
		// 超时则停止重试。StopRetry 不触发 exhausted 回调, 故此处自行上报终态
		if time.Since(ws.CreatedAt) > maxWaitDuration {
			reportInitFinished(ws, metrics.StatusTimeout)
			log.Errorf(ctx, "workspace %s init timeout after %v, give up: %v", ws.ID, maxWaitDuration, err)
			return errors.Wrapf(taskq.ErrStopRetry,
				"get BKM project %s timeout after %v: %v", ws.ID, maxWaitDuration, err)
		}
		// 未就绪，等待下次重试
		log.Infof(ctx, "get BKM project %s failed: %v, will retry", ws.ID, err)
		return errors.Wrap(taskq.ErrFixedRetry, "bkm project not ready")
	}

	// BKM 项目就绪，执行激活工作空间
	// APM 创建成功后，异步将 workspace 下 admin/sre 人员同步到新告警组
	// 告警组同步自带最长 10s 的 NotFound 退避重试，同步执行会让本任务按环境数
	// 累计占住 worker 并发槽位，批量建空间时足以把部署状态轮询等短任务饿死
	userGroupService := bkmmodel.NewUserGroupService(database.DB())
	syncMembers := func(envName string) {
		go userGroupService.SyncMembersForEnvWithRetry(context.WithoutCancel(ctx), ws, envName, ws.Creator)
	}
	if err = ActivateWorkspace(ctx, ws, bkmProject, syncMembers); err != nil {
		return errors.Wrap(taskq.ErrFixedRetry, err.Error())
	}

	reportInitFinished(ws, metrics.StatusOK)
	return nil
}

// GetBKMSpace 按容器项目 Code 查询工作空间对应的蓝鲸监控空间。
// 监控空间尚未创建时返回 ErrBKMSpaceNotReady；客户端创建等配置类错误原样返回，不可当作未就绪重试。
func GetBKMSpace(ctx context.Context, ws *workspace.Workspace) (*bkmonitor.Space, error) {
	client, err := bkmonitor.NewMonitorClient(ws.Creator)
	if err != nil {
		return nil, errors.Wrap(err, "create bkmonitor client")
	}
	space, err := client.GetMetadataSpaceDetail(ctx, ws.BkSystems.BkBCSProjectCode)
	if err != nil {
		return nil, errors.Wrapf(ErrBKMSpaceNotReady,
			"get bkmonitor space of bcs project %s: %v", ws.BkSystems.BkBCSProjectCode, err)
	}
	return space, nil
}

// ActivateWorkspace 用已就绪的监控空间激活工作空间：给空间角色授予监控/日志权限，回写监控空间 ID 并将空间改为就绪，
// 再为空间下的所有环境创建并绑定 APM。各步骤可重复执行。
//
// 每个环境的 APM 绑定成功后调用 syncMembers，由调用方决定如何把空间成员同步到该环境的告警组
func ActivateWorkspace(
	ctx context.Context,
	ws *workspace.Workspace,
	bkmProject *bkmonitor.Space,
	syncMembers func(envName string),
) error {
	permMgr := perm.NewManager()

	// 给空间角色加上权限
	workspaceAuthData := bkiam.WorkspaceData{
		WorkspaceID:   ws.ID,
		WorkspaceName: ws.DisplayName,
		BKMonitor: &bkiam.BKMonitorOptions{
			SpaceID:   fmt.Sprintf("%d", bkmProject.ID),
			SpaceName: bkmProject.SpaceName,
		},
		BKLog: &bkiam.BKLogOptions{
			SpaceID:   fmt.Sprintf("%d", bkmProject.ID),
			SpaceName: bkmProject.SpaceName,
		},
	}
	if err := permMgr.UpdateWorkspaceAdmin(ctx, workspaceAuthData); err != nil {
		return errors.Wrapf(err, "update workspace admin %s", ws.ID)
	}
	if err := permMgr.UpdateWorkspaceScopeBuiltinRoles(ctx, workspaceAuthData); err != nil {
		return errors.Wrapf(err, "update workspace scope builtin roles %s", ws.ID)
	}

	// 持启停锁写回项目 ID。用户在初始化完成前停用的空间保持停用
	projectID := cast.ToString(bkmProject.ID)
	err := statechange.NewWorkspaceStateChanger(database.DB(), ws.ID).MarkReady(ctx, projectID, projectID)
	if err != nil {
		return errors.Wrapf(err, "activate workspace %s", ws.ID)
	}

	// 确保空间下的所有环境都有对应 ApmApp, 并添加 APM 相关环境变量
	db := database.DB()
	apmService := bkmmodel.NewApmService(db)

	envs, err := store.Of(db, envmodel.EnvMeta).List(ctx, envmodel.StdEnvsIn(ws.ID), envmodel.NewestFirst())
	if err != nil {
		return errors.Wrapf(err, "list envs for workspace %s", ws.ID)
	}
	for _, env := range envs {
		if _, err = apmService.CreateAndBindToEnv(
			ctx,
			env.ID,
			env.Name,
			ws.BkSystems.BkBCSProjectCode,
			bkmmodel.CreateApmInstParams{
				WorkspaceID:  ws.ID,
				Username:     ws.Creator,
				BkmProjectID: bkmProject.ID,
			},
		); err != nil {
			return errors.Wrapf(err, "create and bind apm to env %s/%s", ws.ID, env.Name)
		}

		// 监控侧 APM 创建是一个很消耗资源的操作，等待 500ms，避免频繁调用
		time.Sleep(500 * time.Millisecond)

		syncMembers(env.Name)
	}

	// 监控项目就绪前创建的自定义角色还没有监控授权，按各环境绑定的 APM 应用补上。
	// 空间已经就绪，这里失败不重试整个激活任务，重新保存这些角色即可补齐
	if err = customrole.ReapplyAll(ctx, db, permMgr, ws.ID); err != nil {
		log.Errorf(ctx, "reapply custom roles of workspace %s failed: %v", ws.ID, err)
	}
	return nil
}

// onExhausted 在重试耗尽时上报失败终态。
func onExhausted(ctx context.Context, workspaceID string, lastErr error) {
	log.Errorf(ctx, "workspace init task exhausted for %s: %v", workspaceID, lastErr)

	ws, err := store.Of(database.DB(), workspace.Meta).Get(ctx, workspace.ByWorkspaceID(workspaceID))
	if err != nil {
		log.Errorf(ctx, "workspace init exhausted: get workspace %s: %v", workspaceID, err)
		return
	}
	reportInitFinished(ws, metrics.StatusErr)
}

// reportInitFinished 上报初始化终态结果与耗时, 耗时自 workspace 创建起算
func reportInitFinished(ws *workspace.Workspace, status string) {
	metrics.WorkspaceInitFinished(status, ws.CreatedAt)
}
