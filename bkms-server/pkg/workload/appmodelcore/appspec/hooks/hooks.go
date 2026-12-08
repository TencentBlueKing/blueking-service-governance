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

// Package hooks 注册应用规格（AppSpec）相关的领域事件钩子，如环境删除时清理其环境级 AppSpec。
package hooks

import (
	"context"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// CleanupEnvSpecHookName 标识环境删除前清理其环境级 AppSpec 的钩子。
const CleanupEnvSpecHookName = "appspec.cleanup_env_spec"

// RegisterDeleteHooks 注册 AppSpec 相关的环境删除钩子。
func RegisterDeleteHooks(db *mongo.Database) {
	bkmsenv.RegisterDeleteHook(
		CleanupEnvSpecHookName,
		NewCleanupEnvSpecHook(db),
	)
}

// NewCleanupEnvSpecHook 创建清理环境级 AppSpec 的钩子。
//
// 按环境名批量删除：标准环境的文档归属其下所有应用，特性环境的文档归属其所属应用。
// 默认 AppSpec（EnvName=""）不属于任何环境，不受影响。
func NewCleanupEnvSpecHook(db *mongo.Database) bkmsenv.DeleteHook {
	return func(ctx context.Context, environment envmodel.Environment) error {
		if err := appspec.DeleteByEnv(ctx, db, environment.Name); err != nil {
			return errors.Wrapf(err, "delete app specs of environment %s", environment.Name)
		}
		return nil
	}
}
