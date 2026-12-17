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

	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
)

// ApmTelemetryType APM 数据上报类型
type ApmTelemetryType string

const (
	// ApmTelemetryTypeMetric 指标
	ApmTelemetryTypeMetric ApmTelemetryType = "metric"
	// ApmTelemetryTypeLog 日志
	ApmTelemetryTypeLog ApmTelemetryType = "log"
	// ApmTelemetryTypeTrace 调用链
	ApmTelemetryTypeTrace ApmTelemetryType = "trace"
	// ApmTelemetryTypeProfiling 性能分析
	ApmTelemetryTypeProfiling ApmTelemetryType = "profiling"
)

// ApmTelemetry 环境绑定的 APM 数据上报开关状态
type ApmTelemetry struct {
	// ApmID APM ID
	ApmID int64
	// ApmName APM 名称
	ApmName string
	// MetricEnabled 是否开启指标上报
	MetricEnabled bool
	// LogEnabled 是否开启日志上报
	LogEnabled bool
	// TraceEnabled 是否开启调用链上报
	TraceEnabled bool
	// ProfilingEnabled 是否开启性能分析上报
	ProfilingEnabled bool
	// AssociatedEnvs APM 关联的环境列表
	AssociatedEnvs []EnvInfo
}

// ApmTelemetryParams 查询或变更 APM 数据上报开关所需的参数
type ApmTelemetryParams struct {
	// Username 用于创建 bkmonitor 客户端的用户名
	Username string
	// BkmProjectID 蓝鲸监控项目 ID
	BkmProjectID int64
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
