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

package migration

import (
	"context"
	"fmt"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/database"
	bkmmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	workspacetask "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/taskqtask/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// NewActivateWorkspaceCmd 手动激活停留在初始化中的工作空间，或补齐部分激活失败后的残留状态。
//
// 空间创建后由异步任务轮询蓝鲸监控空间，监控空间超过轮询窗口（自空间创建起 10 分钟）才就绪时任务放弃，
// 空间一直停留在初始化中：监控空间 ID 没有回写，空间角色也没有监控/日志权限。
// 本命令对指定空间执行与异步任务相同的激活流程：
//  1. 按容器项目 Code 查询监控空间，仍未就绪时报错
//  2. 给分级管理员与空间内置角色授予监控/日志权限
//  3. 回写监控/日志空间 ID，空间状态改为就绪
//  4. 为空间下的所有环境创建并绑定 APM，并把空间成员同步到各环境的告警组
//
// 接受 Processing（初始化卡住）与 Ready（激活中途失败后的幂等重入补齐 APM / 权限）。
// 仅刷新 IAM 权限请用 refresh_workspace_bkmonitor_perms。
//
// 必填参数：
//
//	--srvCfg：业务配置文件路径
//	--workspace-id：待激活的空间 ID，多个用逗号分隔
func NewActivateWorkspaceCmd() *cobra.Command {
	var srvCfg string
	var dryRun bool
	var workspaceIDs []string

	cmd := &cobra.Command{
		Use:          "activate_workspace",
		Short:        "手动激活或补齐监控空间相关初始化未完成的工作空间",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg, err := config.Load(ctx, srvCfg)
			if err != nil {
				return errors.Wrap(err, "load config")
			}
			if err = log.InitDefaultLogger(cfg.Logging); err != nil {
				return errors.Wrap(err, "init logger")
			}

			database.InitClient(ctx, cfg.Mongo)
			storereg.Init(ctx)

			return activateWorkspaces(ctx, store.Of(storereg.G().DB, workspace.Meta), lo.Uniq(workspaceIDs), dryRun)
		},
	}

	cmd.Flags().StringVar(&srvCfg, "srvCfg", "", "server config file")
	cmd.Flags().StringSliceVar(&workspaceIDs, "workspace-id", nil, "workspace IDs to activate (comma-separated)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only check the bkmonitor space, do not grant or write anything")
	_ = cmd.MarkFlagRequired("srvCfg")
	_ = cmd.MarkFlagRequired("workspace-id")

	return cmd
}

// activateWorkspaces 逐个激活空间，单个失败不影响其余空间，最后汇总失败的空间 ID
func activateWorkspaces(
	ctx context.Context, workspaces *workspace.WorkspaceStore, workspaceIDs []string, dryRun bool,
) error {
	var failedIDs []string
	for _, id := range workspaceIDs {
		if err := activateWorkspace(ctx, workspaces, id, dryRun); err != nil {
			log.Errorf(ctx, "activate workspace %s failed: %v", id, err)
			failedIDs = append(failedIDs, id)
		}
	}

	log.Infof(ctx, "activate_workspace completed: total=%d, failed=%d, dryRun=%v",
		len(workspaceIDs), len(failedIDs), dryRun)
	if len(failedIDs) > 0 {
		return errors.Errorf("activate workspaces failed: %s", strings.Join(failedIDs, ","))
	}
	return nil
}

func activateWorkspace(ctx context.Context, workspaces *workspace.WorkspaceStore, id string, dryRun bool) error {
	ws, err := workspaces.Get(ctx, workspace.ByWorkspaceID(id), store.TenantAll())
	if err != nil {
		return errors.Wrapf(err, "get workspace %s", id)
	}
	// Processing：监控就绪过晚卡住；Ready：ActivateWorkspace 落库后 APM 中途失败，需幂等重入补齐
	if ws.State != workspace.StateProcessing && ws.State != workspace.StateReady {
		return errors.Errorf("workspace %s is %s, only %s or %s workspaces can be activated",
			id, ws.State, workspace.StateProcessing, workspace.StateReady)
	}
	// 与异步任务一致：以空间所属租户、空间创建者的身份执行
	ctx = auth.WithUser(store.ScopeToTenant(ctx, ws.TenantID), auth.NewUserByID(ws.Creator))

	space, err := workspacetask.GetBKMSpace(ctx, ws)
	if err != nil {
		if errors.Is(err, workspacetask.ErrBKMSpaceNotReady) {
			return errors.Wrap(err, "bkmonitor space is not ready yet")
		}
		return err
	}
	fmt.Printf("workspace %s: bcs project %s -> bkmonitor space %d (%s)\n",
		ws.ID, ws.BkSystems.BkBCSProjectCode, space.ID, space.SpaceName)

	if dryRun {
		envs, listErr := store.Of(database.DB(), envmodel.EnvMeta).List(ctx, envmodel.StdEnvsIn(ws.ID))
		if listErr != nil {
			return errors.Wrapf(listErr, "list envs for workspace %s", ws.ID)
		}
		envNames := lo.Map(envs, func(e envmodel.Environment, _ int) string { return e.Name })
		fmt.Printf("  [dry-run] will grant bkmonitor/bklog perms, set state to %s, bind APM for envs: %s\n",
			workspace.StateReady, strings.Join(envNames, ","))
		return nil
	}

	// 命令执行完即退出，告警组成员同步需同步执行，不能像异步任务那样放到后台
	userGroupService := bkmmodel.NewUserGroupService(database.DB())
	var envNames []string
	syncMembers := func(envName string) {
		userGroupService.SyncMembersForEnvWithRetry(ctx, ws, envName, ws.Creator)
		envNames = append(envNames, envName)
	}
	if err = workspacetask.ActivateWorkspace(ctx, workspaces, ws, space, syncMembers); err != nil {
		return errors.Wrapf(err, "activate workspace %s", ws.ID)
	}
	fmt.Printf("  activated, APM bound for envs: %s\n", strings.Join(envNames, ","))
	return nil
}
