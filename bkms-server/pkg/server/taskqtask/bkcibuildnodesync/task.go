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

// Package bkcibuildnodesync 实现工作空间构建机绑定变更后的内置流水线异步同步任务
package bkcibuildnodesync

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

const (
	taskName = "bkci.sync_build_node"
	maxRetry = 5
)

// Args 工作空间构建机绑定变更后的内置流水线同步任务参数
// 只携带工作空间标识，操作人身份与租户随 taskq envelope 传递；执行时现查最新绑定
type Args struct {
	WorkspaceID string `json:"workspaceID"`
}

// String 实现 fmt.Stringer，供 taskq 在任务起止日志中输出工作空间标识
func (a Args) String() string {
	return fmt.Sprintf("workspaceID=%s", a.WorkspaceID)
}

// Task 工作空间构建机变更后的流水线批量同步任务
var Task = taskq.NewTaskType(taskName, handle, asynq.MaxRetry(maxRetry)).
	OnExhausted(onExhausted)

// Enqueue 投递工作空间构建机同步任务
func Enqueue(ctx context.Context, args Args) error {
	return errors.Wrapf(
		taskq.Enqueue(ctx, Task.NewTask(args)),
		"enqueue bkci build node sync task for workspace %s",
		args.WorkspaceID,
	)
}

func handle(ctx context.Context, args Args) error {
	if args.WorkspaceID == "" {
		return errors.Wrap(taskq.ErrStopRetry, "workspaceID is empty")
	}
	reg := storereg.G()
	if reg == nil || reg.DB == nil {
		return errors.Wrap(taskq.ErrStopRetry, "database not initialized")
	}
	if user, err := auth.GetUser(ctx); err != nil || user.ID == "" {
		return errors.Wrap(taskq.ErrStopRetry, "auth user not found in context")
	}

	if err := bkci.NewPipelineManager(reg.DB, args.WorkspaceID).SyncBuildAgent(ctx); err != nil {
		return errors.Wrapf(err, "run build node sync task for workspace %s", args.WorkspaceID)
	}
	return nil
}

// onExhausted 在重试耗尽后仅记录最终失败日志，不回滚构建机绑定
// （共享内置流水线由后续构建下发兜底对齐，触发专用流水线在下次 Ensure 时对齐）
func onExhausted(ctx context.Context, args Args, lastErr error) {
	log.Errorf(ctx, "bkci build node pipeline sync exhausted, giving up: %s err=%v", args, lastErr)
}
