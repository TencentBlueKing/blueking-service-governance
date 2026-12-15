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
	"github.com/pkg/errors"

	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
)

var (
	// ErrEnvUninstalling 环境正在卸载，拒绝下发部署
	ErrEnvUninstalling = errors.New("app is being uninstalled from the environment")
	// ErrEnvRolledBack 环境的分批发布已回滚，最新部署记录的镜像不是实际运行的版本，不能沿用
	ErrEnvRolledBack = errors.New("batch release of the environment has been rolled back")
	// ErrInplaceNotSupportedOnFederation 联邦集群不支持原地更新实例
	ErrInplaceNotSupportedOnFederation = errors.New("inplace update is not supported on federation cluster")
	// ErrNoDeployEnvPerm 用户没有环境的部署权限，权限中心返回的原因折叠在错误信息中
	ErrNoDeployEnvPerm = errors.New("no permission to deploy to the environment")
	// ErrUpdateModeNotImplemented 更新方式尚未接入编排
	ErrUpdateModeNotImplemented = errors.New("update mode is not implemented")
)

// DeployError 环境已通过校验、调用部署服务下发时失败，调用方按单环境部署的规则处理 Err
type DeployError struct {
	// Env 下发的目标环境
	Env *envmodel.Environment
	// Err 部署服务返回的错误
	Err error
}

// Error 返回带目标环境的错误信息
func (e *DeployError) Error() string {
	return "deploy to env " + e.Env.Name + ": " + e.Err.Error()
}

// Unwrap 返回部署服务的错误，使 errors.Is / As 能识别其中的领域错误
func (e *DeployError) Unwrap() error {
	return e.Err
}
