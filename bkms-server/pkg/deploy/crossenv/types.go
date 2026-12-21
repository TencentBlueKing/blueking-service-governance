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

package crossenv

import (
	"context"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	appmodeldeploysvc "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel/service"
)

// Deployer 下发单个环境的部署，由 appmodeldeploysvc.Service 实现
type Deployer interface {
	Deploy(ctx context.Context, app *bkmsapp.Application, params appmodeldeploysvc.DeployParams) (string, error)
	UpdateAllInstances(
		ctx context.Context, app *bkmsapp.Application, params appmodeldeploysvc.InstancesUpdateParams,
	) (string, error)
}

// Target 一个目标环境
type Target struct {
	EnvName string
	// Replicas 副本数，为 nil 时保持当前副本数；仅镜像时忽略
	Replicas *int32
}

// Result 一个目标环境的下发结果
type Result struct {
	EnvName string
	// DeployID 下发成功时的部署记录 ID
	DeployID string
	// ImageTag 下发使用的镜像 Tag，仅配置时为该环境沿用的 Tag；尚未确定时为空
	ImageTag string
	// Err 校验或下发失败的原因，成功时为 nil
	Err error
}

// CheckResult 一个环境的预检查结果
type CheckResult struct {
	EnvName string
	// ImageTag 仅配置且可部署时为该环境沿用的镜像 Tag，其余为空
	ImageTag string
	// Err 不能按该更新方式部署的原因，可部署时为 nil
	Err error
}
