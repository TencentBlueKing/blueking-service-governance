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

package bkerrs

// ErrDetailCode 错误详情码，用于标记某类具体的错误，如删除工作空间失败、创建环境失败等，推荐开发者按需定义
// 重要：在业务逻辑中所有 bkerrs.NewDetail() 调用，都应使用该处枚举值之一，以便后续统一管理，单元测试则不做限制！
type ErrDetailCode string

const (
	// ErrDetailCodeIAMNoPermission 无 IAM 权限
	ErrDetailCodeIAMNoPermission ErrDetailCode = "IAM_NO_PERMISSION"

	// ErrDetailCodeAPMConfigMissing APM 配置缺失
	ErrDetailCodeAPMConfigMissing ErrDetailCode = "APM_CONFIG_MISSING"

	// ErrDetailCodeTrpcAdminPrecheckFailed trpc admin 配置预检查失败
	ErrDetailCodeTrpcAdminPrecheckFailed ErrDetailCode = "TRPC_ADMIN_PRECHECK_FAILED"

	// ErrDetailCodeAppConfigFileVersionConflict 应用配置文件版本冲突
	ErrDetailCodeAppConfigFileVersionConflict ErrDetailCode = "APP_CONFIG_FILE_VERSION_CONFLICT"

	// ErrDetailCodeAppConfigFileMountIdentityConflict 同应用下已存在相同文件名和挂载目录的配置文件
	ErrDetailCodeAppConfigFileMountIdentityConflict ErrDetailCode = "APP_CONFIG_FILE_MOUNT_IDENTITY_CONFLICT"

	// ErrDetailCodeNotFullyReleased BSCP 服务未全量发布
	ErrDetailCodeNotFullyReleased ErrDetailCode = "BSCP_NOT_FULLY_RELEASED"

	// ErrDetailCodeImageRepositoryAuthRequired 同步或删除镜像时仓库认证失败或权限不足
	ErrDetailCodeImageRepositoryAuthRequired ErrDetailCode = "IMAGE_REPOSITORY_AUTH_REQUIRED"

	// ErrDetailCodeImageRepositoryNotFound 刷新镜像时镜像仓库为空或不存在
	ErrDetailCodeImageRepositoryNotFound ErrDetailCode = "IMAGE_REPOSITORY_NOT_FOUND"

	// ErrDetailCodeBSCPNoPermission BSCP 服务无权限
	ErrDetailCodeBSCPNoPermission ErrDetailCode = "BSCP_NO_PERMISSION"

	// ErrDetailCodeBSCPDisabled 当前环境关闭了 BSCP 对接
	ErrDetailCodeBSCPDisabled ErrDetailCode = "BSCP_DISABLED"

	// ErrDetailCodeKubeInsightDisabled 当前环境关闭了 KubeInsight（集群诊断）对接
	ErrDetailCodeKubeInsightDisabled ErrDetailCode = "KUBE_INSIGHT_DISABLED"

	// ErrDetailCodeComponentNotInstalled 环境所在集群未安装所需的组件（通过 module 区分具体组件）
	ErrDetailCodeComponentNotInstalled ErrDetailCode = "COMPONENT_NOT_INSTALLED"

	// ErrDetailCodeBuildLogUnavailable 构建日志已过期或已清理
	ErrDetailCodeBuildLogUnavailable ErrDetailCode = "BUILD_LOG_UNAVAILABLE"

	// ErrDetailCodeEnvClusterNamespaceOccupied 环境绑定的集群+命名空间已被其他环境占用
	ErrDetailCodeEnvClusterNamespaceOccupied ErrDetailCode = "ENV_CLUSTER_NAMESPACE_OCCUPIED"

	// ErrDetailCodeSharedNamespaceUnsupported 与其他环境共用命名空间的环境不支持该部署（如 Helm 应用、使用组件）
	ErrDetailCodeSharedNamespaceUnsupported ErrDetailCode = "SHARED_NAMESPACE_UNSUPPORTED"

	// ErrDetailCodeScopedEnvVarKeyConflict 同一作用域内环境变量 Key 已存在
	ErrDetailCodeScopedEnvVarKeyConflict ErrDetailCode = "SCOPED_ENV_VAR_KEY_CONFLICT"

	// ErrDetailCodePolarisAccessPointInUse 北极星接入点仍绑定着集群，或仍有北极星配置固定使用它
	ErrDetailCodePolarisAccessPointInUse ErrDetailCode = "POLARIS_ACCESS_POINT_IN_USE"
	// ErrDetailCodePolarisClusterInUse 集群上有环境被北极星配置使用，不能解绑或换绑
	ErrDetailCodePolarisClusterInUse ErrDetailCode = "POLARIS_CLUSTER_IN_USE"
	// ErrDetailCodeClusterTokenInUse 集群 Token 仍被集群使用，不能删除
	ErrDetailCodeClusterTokenInUse ErrDetailCode = "CLUSTER_TOKEN_IN_USE"
	// ErrDetailCodeWorkspaceClusterInUse 集群仍被环境或北极星集群绑定使用，不能移除
	ErrDetailCodeWorkspaceClusterInUse ErrDetailCode = "WORKSPACE_CLUSTER_IN_USE"
	// ErrDetailCodeClusterNotRegistered 集群未接入空间，需要先在集群管理中接入
	ErrDetailCodeClusterNotRegistered ErrDetailCode = "CLUSTER_NOT_REGISTERED"
	// ErrDetailCodeClusterTokenUnauthorized BCS 网关拒绝了空间的集群 Token：Token 无效，或所属用户没有权限
	ErrDetailCodeClusterTokenUnauthorized ErrDetailCode = "CLUSTER_TOKEN_UNAUTHORIZED" // #nosec G101 -- 错误详情码，不是凭证

	// ErrDetailCodeInvalidField 请求参数中的字段不合法，message 形如 "<字段>: <校验规则>"
	ErrDetailCodeInvalidField ErrDetailCode = "INVALID_FIELD"

	// ErrDetailCodeLinkedSystemResEnableFailed 启用工作空间时关联资源启用失败（通过 module 区分平台）
	ErrDetailCodeLinkedSystemResEnableFailed ErrDetailCode = "LINKED_SYSTEM_RESOURCE_ENABLE_FAILED"

	// ErrDetailCodeLinkedSystemResStateChangeDisabled 当前环境关闭了工作空间关联资源启停
	ErrDetailCodeLinkedSystemResStateChangeDisabled ErrDetailCode = "LINKED_SYSTEM_RESOURCE_STATE_CHANGE_DISABLED"
)
