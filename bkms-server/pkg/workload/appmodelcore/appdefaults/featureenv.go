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

package appdefaults

import (
	"context"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/devmode"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// featureEnvAppSpecInitializer implements bkmsenv.FeatureEnvAppSpecInitializer
// on top of the workspace application default rules.
type featureEnvAppSpecInitializer struct {
	db *mongo.Database
}

var _ bkmsenv.FeatureEnvAppSpecInitializer = &featureEnvAppSpecInitializer{}

// NewFeatureEnvAppSpecInitializer creates a feature environment AppSpec
// initializer that materializes matching workspace rules for a new feature
// environment.
func NewFeatureEnvAppSpecInitializer(db *mongo.Database) bkmsenv.FeatureEnvAppSpecInitializer {
	return &featureEnvAppSpecInitializer{db: db}
}

// Initialize resolves the workspace rules matching the environment type and
// persists the resulting environment-level AppSpec. Nothing is written when no
// rule matches.
//
// 涉及集合：workspace_app_spec_rules、app_specs
func (i *featureEnvAppSpecInitializer) Initialize(
	ctx context.Context, app *bkmsapp.Application, env *envmodel.Environment,
) error {
	spec, err := ResolveForEnv(
		ctx, i.db, env.WorkspaceID, env.OwnerAppID, env.Name, env.Type,
		func() devmode.Props { return mods.Of(app).DevMode.Props },
	)
	if err != nil {
		return errors.Wrapf(err, "resolve workspace app spec rules for feature environment %s", env.Name)
	}
	if spec == nil {
		return nil
	}
	if err := appspec.SetEnv(ctx, i.db, spec); err != nil {
		return errors.Wrapf(err, "set initial app spec for feature environment %s", env.Name)
	}
	return nil
}
