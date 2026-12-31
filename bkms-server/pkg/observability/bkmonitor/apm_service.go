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

// Package bkmonitor 提供蓝鲸监控相关功能
package bkmonitor

import (
	"context"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

// apmEnvVarKeys 绑定 APM 时写入环境的内置环境变量，解除绑定时按这些 key 清理
var apmEnvVarKeys = []string{
	bkmsenv.EnvVarNameApmGRPCAPI,
	bkmsenv.EnvVarNameApmHTTPAPI,
	bkmsenv.EnvVarNameApmToken,
}

// ApmService encapsulates APM instance config business logic, including remote fetching,
// local persistence, environment binding, and environment variable management.
type ApmService struct {
	db *mongo.Database
}

var _ bkmsenv.FeatureEnvApmBinder = &ApmService{}

// NewApmService creates a new ApmService instance.
func NewApmService(db *mongo.Database) *ApmService {
	return &ApmService{db: db}
}

func (s *ApmService) apms() *ApmInstConfigStore {
	return store.Of(s.db, ApmInstConfigMeta)
}

// Get retrieves an APM instance config record from local store by apmID.
// If not found locally, it fetches from bkmonitor remote API and persists to local store.
func (s *ApmService) Get(
	ctx context.Context,
	apmID int64,
	param CreateApmInstParams,
) (*ApmInstConfig, error) {
	// Try local store first
	apm, err := s.apms().Get(ctx, ApmByApmID(apmID))
	if err == nil {
		return apm, nil
	}
	if !errors.Is(err, ErrApmInstConfigNotFound) {
		return nil, errors.Wrap(err, "get apm from store")
	}

	// Not found locally, fetch from remote
	client, err := bkmapi.NewMonitorClient(param.Username)
	if err != nil {
		return nil, errors.Wrap(err, "new bkmonitor client")
	}
	targetApmApp, err := client.GetApmApp(ctx, param.BkmProjectID, apmID, "")
	if err != nil {
		return nil, errors.Wrapf(err, "get apm %d from bkmonitor", apmID)
	}

	newApm := &ApmInstConfig{
		WorkspaceID: param.WorkspaceID,
		ApmID:       targetApmApp.ID,
		Name:        targetApmApp.AppName,
		Token:       targetApmApp.Token,
	}
	if err = s.apms().Create(ctx, newApm); err != nil {
		return nil, errors.Wrap(err, "create apm in store")
	}
	return newApm, nil
}

// BindToEnv binds an APM record to the specified environment.
// It performs the following steps:
// 1. Unbind the environment from all existing APM associations
// 2. Bind the environment to the target APM
// 3. Write/update APM-related environment variables
func (s *ApmService) BindToEnv(
	ctx context.Context,
	apm *ApmInstConfig,
	envID bson.ObjectID,
	envName string,
) error {
	// 1. Clear old associations
	if err := UnbindEnvFromAll(ctx, s.db, envID); err != nil {
		metrics.BindEnvApmFailed(apm.WorkspaceID, envName, "unbind_old_failed")
		return errors.Wrap(err, "remove env from all apms")
	}

	// 2. Establish new association
	if err := BindEnv(ctx, s.db, apm.ID, envID, envName); err != nil {
		metrics.BindEnvApmFailed(apm.WorkspaceID, envName, "bindenv_failed")
		return errors.Wrap(err, "add env to apm")
	}

	// 3. Write/update APM environment variables
	apmApp := &bkmapi.ApmApp{
		ID:      apm.ApmID,
		Token:   apm.Token,
		AppName: apm.Name,
	}
	if err := s.upsertApmEnvVars(ctx, apm.WorkspaceID, envName, apmApp); err != nil {
		metrics.BindEnvApmFailed(apm.WorkspaceID, envName, "upsert_envvars_failed")
		return errors.Wrap(err, "upsert apm env vars")
	}

	return nil
}

// InheritApm implements bkmsenv.FeatureEnvApmBinder. It binds the APM of the source environment
// to the target environment, and does nothing when the source environment has no APM bound.
func (s *ApmService) InheritApm(ctx context.Context, source, target envmodel.Environment) error {
	apm, err := s.apms().Get(ctx, ApmBoundToEnv(source.ID))
	if errors.Is(err, ErrApmInstConfigNotFound) {
		log.Infof(ctx, "source env %s has no apm bound, skip binding apm to env %s", source.Name, target.Name)
		return nil
	}
	if err != nil {
		return errors.Wrapf(err, "get apm bound to env %s", source.Name)
	}
	return s.BindToEnv(ctx, apm, target.ID, target.Name)
}

// UnbindApm implements bkmsenv.FeatureEnvApmBinder. It unbinds the APM from a single environment
// and removes the built-in environment variables written by BindToEnv. Other environments bound
// to the same APM are not affected. It is idempotent and succeeds when the env has no APM bound.
func (s *ApmService) UnbindApm(ctx context.Context, env *envmodel.Environment) error {
	// 最后才解除关联：删除变量失败时环境仍为已关联状态，用户可以重试
	if err := envvars.BatchDeleteBuiltinByKey(
		ctx, s.db, env.WorkspaceID, envvartypes.ScopeEnv(env.Name), apmEnvVarKeys,
	); err != nil {
		return errors.Wrapf(err, "delete apm env vars of env %s", env.Name)
	}
	return UnbindEnvFromAll(ctx, s.db, env.ID)
}

func (s *ApmService) upsertApmEnvVars(
	ctx context.Context,
	workspaceID string,
	envName string,
	apmData *bkmapi.ApmApp,
) error {
	if apmData == nil {
		return errors.New("apm data is nil")
	}

	// APM 采集地址在配置为空时跳过下发，避免向业务应用写入空的 API 环境变量，导致业务侧 SDK 行为不可控
	// 下发给业务应用的地址与 bkms-server 自身上报地址（BkMonitorConfig.APM*）相互独立
	envVars := make([]envvars.ScopedEnvVar, 0, 3)
	if config.G.BkMonitor.AppAPMEndpoint != "" {
		envVars = append(envVars, envvars.ScopedEnvVar{
			Key:         bkmsenv.EnvVarNameApmGRPCAPI,
			Value:       config.G.BkMonitor.AppAPMEndpoint,
			IsBuiltin:   true,
			IsSensitive: false,
			Description: "APM gRPC 采集地址",
		})
	}
	if config.G.BkMonitor.AppAPMHttpEndpoint != "" {
		envVars = append(envVars, envvars.ScopedEnvVar{
			Key:         bkmsenv.EnvVarNameApmHTTPAPI,
			Value:       config.G.BkMonitor.AppAPMHttpEndpoint,
			IsBuiltin:   true,
			IsSensitive: false,
			Description: "APM HTTP 采集地址",
		})
	}
	envVars = append(envVars, envvars.ScopedEnvVar{
		Key:         bkmsenv.EnvVarNameApmToken,
		Value:       apmData.Token,
		IsBuiltin:   true,
		IsSensitive: true,
		Description: "APM 采集 token",
	})

	return envvars.BatchUpsertByKey(ctx, s.db, workspaceID, envvartypes.ScopeEnv(envName), envVars)
}

// CreateAndBindToEnv creates (or reuses) an APM app for the given environment and binds it.
// It performs the following steps:
// 1. Check if a local APM with the same name already exists
// 2. If not, call bkmonitor API to create the APM, then persist locally
// 3. Bind the APM to the environment and write environment variables
func (s *ApmService) CreateAndBindToEnv(
	ctx context.Context,
	envID bson.ObjectID,
	envName, bcsProjectCode string,
	param CreateApmInstParams,
) (*ApmInstConfig, error) {
	// 1. Check local store for existing APM with same name
	apm, err := s.apms().Get(ctx, ApmByName(param.WorkspaceID, envName))
	if err != nil && !errors.Is(err, ErrApmInstConfigNotFound) {
		return nil, errors.Wrap(err, "get apm by name")
	}

	// 2. If not found locally, create via remote API and persist
	if apm == nil {
		client, cErr := bkmapi.NewMonitorClient(param.Username)
		if cErr != nil {
			return nil, errors.Wrap(cErr, "new bkmonitor client")
		}
		apmData, cErr := client.GetOrCreate(
			ctx,
			param.BkmProjectID,
			bcsProjectCode,
			envName,
			envName,
			param.Username,
			param.WorkspaceID,
		)
		if cErr != nil {
			return nil, errors.Wrap(cErr, "create or get apm app")
		}
		apm, err = s.Get(ctx, apmData.ID, param)
		if err != nil {
			return nil, errors.Wrap(err, "get or create apm from remote")
		}
	}

	// 3. Bind to environment
	if err = s.BindToEnv(ctx, apm, envID, envName); err != nil {
		return nil, err
	}

	// 4. Re-read the latest record (BindToEnv has updated associatedEnvs) to ensure consistent return data
	apm, err = s.apms().Get(ctx, ApmByApmID(apm.ApmID))
	if err != nil {
		return nil, errors.Wrap(err, "get apm after binding")
	}

	return apm, nil
}

// GetTelemetry 查询环境绑定 APM 的数据上报开关状态。
func (s *ApmService) GetTelemetry(
	ctx context.Context,
	envID bson.ObjectID,
	param ApmTelemetryParams,
) (*ApmTelemetry, error) {
	apm, err := s.apms().Get(ctx, ApmBoundToEnv(envID))
	if err != nil {
		return nil, errors.Wrapf(err, "get apm bound to env %s", envID.Hex())
	}

	client, err := bkmapi.NewMonitorClient(param.Username)
	if err != nil {
		return nil, errors.Wrap(err, "new bkmonitor client")
	}
	app, err := client.GetApmApp(ctx, param.BkmProjectID, apm.ApmID, "")
	if err != nil {
		return nil, errors.Wrapf(err, "get apm %d detail", apm.ApmID)
	}

	return newApmTelemetry(apm, app), nil
}

// UpdateTelemetry 变更环境绑定 APM 的数据上报开关状态。
// 返回值依次为最新状态、是否实际发生了变更；目标状态与当前状态一致时不调用监控接口。
func (s *ApmService) UpdateTelemetry(
	ctx context.Context,
	envID bson.ObjectID,
	typ ApmTelemetryType,
	enabled bool,
	param ApmTelemetryParams,
) (*ApmTelemetry, bool, error) {
	apm, err := s.apms().Get(ctx, ApmBoundToEnv(envID))
	if err != nil {
		return nil, false, errors.Wrapf(err, "get apm bound to env %s", envID.Hex())
	}

	client, err := bkmapi.NewMonitorClient(param.Username)
	if err != nil {
		return nil, false, errors.Wrap(err, "new bkmonitor client")
	}
	app, err := client.GetApmApp(ctx, param.BkmProjectID, apm.ApmID, "")
	if err != nil {
		return nil, false, errors.Wrapf(err, "get apm %d detail", apm.ApmID)
	}

	if isApmTelemetryEnabled(app, typ) == enabled {
		return newApmTelemetry(apm, app), false, nil
	}

	req := bkmapi.NewSwitchApmApplicationReq(param.BkmProjectID, apm.Name, string(typ))
	if enabled {
		err = client.StartApmApplication(ctx, req)
	} else {
		err = client.StopApmApplication(ctx, req)
	}
	if err != nil {
		return nil, false, errors.Wrapf(err, "switch apm %q telemetry %s to %v", apm.Name, typ, enabled)
	}

	setApmTelemetryEnabled(app, typ, enabled)
	return newApmTelemetry(apm, app), true, nil
}

func newApmTelemetry(apm *ApmInstConfig, app *bkmapi.ApmApp) *ApmTelemetry {
	name := app.AppName
	if name == "" {
		name = apm.Name
	}
	return &ApmTelemetry{
		ApmID:            apm.ApmID,
		ApmName:          name,
		MetricEnabled:    app.IsEnabledMetric,
		LogEnabled:       app.IsEnabledLog,
		TraceEnabled:     app.IsEnabledTrace,
		ProfilingEnabled: app.IsEnabledProfiling,
		AssociatedEnvs:   apm.AssociatedEnvs,
	}
}

func isApmTelemetryEnabled(app *bkmapi.ApmApp, typ ApmTelemetryType) bool {
	switch typ {
	case ApmTelemetryTypeMetric:
		return app.IsEnabledMetric
	case ApmTelemetryTypeLog:
		return app.IsEnabledLog
	case ApmTelemetryTypeTrace:
		return app.IsEnabledTrace
	case ApmTelemetryTypeProfiling:
		return app.IsEnabledProfiling
	default:
		return false
	}
}

func setApmTelemetryEnabled(app *bkmapi.ApmApp, typ ApmTelemetryType, enabled bool) {
	switch typ {
	case ApmTelemetryTypeMetric:
		app.IsEnabledMetric = enabled
	case ApmTelemetryTypeLog:
		app.IsEnabledLog = enabled
	case ApmTelemetryTypeTrace:
		app.IsEnabledTrace = enabled
	case ApmTelemetryTypeProfiling:
		app.IsEnabledProfiling = enabled
	}
}
