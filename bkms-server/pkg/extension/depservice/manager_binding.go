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
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// CreateServiceBinding 创建一个依赖服务和应用间的绑定
func (m *ServiceManager) CreateServiceBinding(
	ctx context.Context,
	params *CreateServiceBindingParams,
) (*model.ServiceBinding, error) {
	if err := validate.Struct(params); err != nil {
		return nil, errors.Wrap(err, "validate params")
	}

	if err := m.validateBindingTargets(ctx, params.AppID, params.WorkspaceID, params.ServiceName,
		params.EnvInstanceMap, params.EnvTypeInstanceMap); err != nil {
		return nil, errors.Wrap(err, "validate binding targets")
	}

	binding := &model.ServiceBinding{
		Name:               params.Name,
		AppID:              params.AppID,
		WorkspaceID:        params.WorkspaceID,
		ServiceName:        params.ServiceName,
		EnvInstanceMap:     params.EnvInstanceMap,
		EnvTypeInstanceMap: params.EnvTypeInstanceMap,
		EnvVars:            params.EnvVars,
		Description:        params.Description,
	}
	if err := m.bindings.Create(ctx, binding); err != nil {
		if errors.Is(err, model.ErrBindingNameExists) {
			return nil, errors.Wrapf(
				err,
				"binding %q already exists for service %s in app %s",
				params.Name, params.ServiceName, params.AppID,
			)
		}
		return nil, errors.Wrap(err, "create service binding")
	}
	return binding, nil
}

// GetServiceBinding 按应用 + 服务 + 名称获取绑定。
func (m *ServiceManager) GetServiceBinding(
	ctx context.Context,
	appID, serviceName, name string,
) (*model.ServiceBinding, error) {
	return m.bindings.Get(ctx, model.ByBindingName(appID, serviceName, name))
}

// ListServiceBindings 列出应用下某服务的全部绑定。
func (m *ServiceManager) ListServiceBindings(
	ctx context.Context,
	appID, serviceName string,
) ([]*model.ServiceBinding, error) {
	bindings, err := m.bindings.List(ctx, model.ByBindingQuery(&model.BindingQueryOptions{
		AppID:       appID,
		ServiceName: serviceName,
	}))
	if err != nil {
		return nil, errors.Wrapf(err, "list service bindings of app %s service %s", appID, serviceName)
	}
	return lo.ToSlicePtr(bindings), nil
}

// UpdateServiceBinding 全量更新绑定的环境映射与环境变量。
func (m *ServiceManager) UpdateServiceBinding(
	ctx context.Context,
	appID, serviceName, name string,
	params *UpdateServiceBindingParams,
) (*model.ServiceBinding, error) {
	if err := validate.Struct(params); err != nil {
		return nil, errors.Wrap(err, "validate params")
	}

	existing, err := m.bindings.Get(ctx, model.ByBindingName(appID, serviceName, name))
	if err != nil {
		return nil, errors.Wrap(err, "get service binding")
	}

	if err = m.validateBindingTargets(ctx, appID, existing.WorkspaceID, serviceName,
		params.EnvInstanceMap, params.EnvTypeInstanceMap); err != nil {
		return nil, errors.Wrap(err, "validate binding targets")
	}

	if err = model.UpdateBinding(ctx, m.bindings, appID, serviceName, name, &model.ServiceBindingUpdateData{
		EnvInstanceMap:     params.EnvInstanceMap,
		EnvTypeInstanceMap: params.EnvTypeInstanceMap,
		EnvVars:            params.EnvVars,
		Description:        params.Description,
	}); err != nil {
		return nil, errors.Wrap(err, "update service binding")
	}
	return m.bindings.Get(ctx, model.ByBindingName(appID, serviceName, name))
}

// DeleteServiceBinding 删除应用侧绑定。
func (m *ServiceManager) DeleteServiceBinding(ctx context.Context, appID, serviceName, name string) error {
	return m.bindings.Delete(ctx, model.ByBindingName(appID, serviceName, name))
}

func (m *ServiceManager) listBindingsByInstance(
	ctx context.Context,
	instID bson.ObjectID,
) ([]model.ServiceBinding, error) {
	bindings, err := m.bindings.List(ctx, model.ByBindingQuery(&model.BindingQueryOptions{InstanceID: instID}))
	if err != nil {
		return nil, errors.Wrapf(err, "list service bindings of instance %s", instID.Hex())
	}
	return bindings, nil
}

// validateBindingTargets 批量校验绑定。类型映射也适用于将来新建的环境，因此实例必须覆盖整个类型。
func (m *ServiceManager) validateBindingTargets(
	ctx context.Context,
	appID, workspaceID, serviceName string,
	byName, byType map[string]bson.ObjectID,
) error {
	ids := lo.UniqValues(byName, byType)
	if len(ids) == 0 {
		return nil
	}
	if lo.Contains(ids, bson.NilObjectID) {
		return errors.Wrap(ErrInvalidArgument, "instance id must not be empty")
	}
	for envType := range byType {
		if !env.IsValidEnvType(envType) {
			return errors.Wrapf(ErrInvalidArgument, "invalid environment type %q", envType)
		}
	}

	envTypes := make(map[string]string, len(byName))
	if len(byName) > 0 {
		envs, err := m.envs.List(ctx, envmodel.InWorkspace(workspaceID), envmodel.AvailableToApp(appID),
			store.Where("name", bson.M{"$in": lo.Keys(byName)}))
		if err != nil {
			return errors.Wrapf(err, "list binding environments for app %s", appID)
		}
		for _, environment := range envs {
			envTypes[environment.Name] = environment.Type
		}
		for name := range byName {
			if _, ok := envTypes[name]; !ok || name == "" {
				return errors.Wrapf(ErrInvalidArgument, "environment %q not found", name)
			}
		}
	}

	insts, err := m.insts.List(ctx, model.InstancesByIDs(ids), store.Where("workspaceID", workspaceID),
		store.Where("serviceName", serviceName))
	if err != nil {
		return errors.Wrapf(err, "list %s instances in workspace %s", serviceName, workspaceID)
	}
	byID := lo.KeyBy(lo.ToSlicePtr(insts), func(inst *model.ServiceInstance) bson.ObjectID { return inst.ID })
	for name, id := range byName {
		if inst := byID[id]; inst == nil || !inst.MatchesEnv(name, envTypes[name]) {
			return errors.Wrapf(ErrInvalidArgument, "instance %s is not available in environment %q", id.Hex(), name)
		}
	}
	for envType, id := range byType {
		if inst := byID[id]; inst == nil || !inst.MatchesEnv("", envType) {
			return errors.Wrapf(
				ErrInvalidArgument,
				"instance %s is not available for environment type %q",
				id.Hex(),
				envType,
			)
		}
	}
	return nil
}
