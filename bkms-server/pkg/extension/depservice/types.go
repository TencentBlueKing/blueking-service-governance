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

package depservice

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/types"
)

// CreateServiceInstanceParams 创建服务实例的参数
type CreateServiceInstanceParams struct {
	// Name 服务实例名称
	Name string `validate:"required"`

	// ServiceName 依赖服务注册的服务名, 对应 model.Service.Name. 如北极星的服务名是 Polaris
	ServiceName string `validate:"required"`
	// PlanName 服务方案名. 一个 Service 可能有多个生成资源实例的方案, 如自注册, 或者第三方接口提供. 具体对应 model.Service.Plans[].Name
	PlanName string `validate:"required"`

	ScopeType   model.ScopeType `validate:"required"`
	WorkspaceID string          `validate:"required"`
	// ScopeValues 环境名或环境类型列表，workspace 时为空。
	ScopeValues []string
	Description string

	Operator string `validate:"required"`

	// Params 是创建服务实例所需的业务参数，需实现 types.ProvisionParams 接口。
	// 其具体类型由对应的 ServiceProvider 实现决定：
	//   - Polaris: 传入 *polaris.CreateParams
	//   - 其他 Provider: 传入对应的强类型参数
	Params types.ProvisionParams `validate:"required"`
}

// ProviderOption 调整单次调用所用的 provider
type ProviderOption func(*providerOptions)

type providerOptions struct {
	planConfig map[string]any
}

// WithPlanConfig 用 cfg 覆盖方案配置中的同名键，只作用于本次调用构造的 provider，不落库。
// 用于同一方案需要按调用方的上下文访问不同后端的场景，例如北极星按接入点覆盖 OpenAPI 地址与鉴权 Token
func WithPlanConfig(cfg map[string]any) ProviderOption {
	return func(o *providerOptions) {
		o.planConfig = cfg
	}
}

// ListServiceInstancesParams 列表查询参数
type ListServiceInstancesParams struct {
	WorkspaceID string
	ServiceName string
	Status      model.InstanceStatus
	ScopeType   model.ScopeType
}

// CreateServiceBindingParams 创建应用侧绑定的参数。
type CreateServiceBindingParams struct {
	Name               string `validate:"required"`
	AppID              string `validate:"required"`
	WorkspaceID        string `validate:"required"`
	ServiceName        string `validate:"required"`
	EnvInstanceMap     map[string]bson.ObjectID
	EnvTypeInstanceMap map[string]bson.ObjectID
	EnvVars            map[string]string
	Description        string
}

// UpdateServiceBindingParams 全量替换绑定的环境映射、环境变量和描述。
type UpdateServiceBindingParams struct {
	EnvInstanceMap     map[string]bson.ObjectID
	EnvTypeInstanceMap map[string]bson.ObjectID
	EnvVars            map[string]string
	Description        string
}
