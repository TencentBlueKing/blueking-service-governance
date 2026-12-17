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

package env

import (
	"context"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

const (
	// ApmTelemetryTypeMetric 指标数据上报
	ApmTelemetryTypeMetric = "metric"
	// ApmTelemetryTypeLog 日志数据上报
	ApmTelemetryTypeLog = "log"
	// ApmTelemetryTypeTrace 调用链数据上报
	ApmTelemetryTypeTrace = "trace"
	// ApmTelemetryTypeProfiling 性能分析数据上报
	ApmTelemetryTypeProfiling = "profiling"
)

// IsValidApmTelemetryType 判断是否为支持的 APM 数据上报类型。
func IsValidApmTelemetryType(typ string) bool {
	switch typ {
	case ApmTelemetryTypeMetric, ApmTelemetryTypeLog, ApmTelemetryTypeTrace, ApmTelemetryTypeProfiling:
		return true
	default:
		return false
	}
}

// IsApmTelemetryEnabled 返回当前状态中指定类型的数据上报是否开启。
func IsApmTelemetryEnabled(telemetry *client.EnvApmTelemetry, typ string) bool {
	switch typ {
	case ApmTelemetryTypeMetric:
		return telemetry.MetricEnabled
	case ApmTelemetryTypeLog:
		return telemetry.LogEnabled
	case ApmTelemetryTypeTrace:
		return telemetry.TraceEnabled
	case ApmTelemetryTypeProfiling:
		return telemetry.ProfilingEnabled
	default:
		return false
	}
}

// GetEnvApmTelemetry 解析环境并查询其绑定 APM 的数据上报开关状态。
func GetEnvApmTelemetry(
	ctx context.Context,
	cli client.Client,
	workspaceID, envName string,
) (*client.Env, *client.EnvApmTelemetry, error) {
	env, err := ResolveEnvByName(ctx, cli, workspaceID, envName)
	if err != nil {
		return nil, nil, errors.Wrap(err, "resolve env")
	}

	telemetry, err := cli.GetEnvApmTelemetry(ctx, env.ID)
	if err != nil {
		return nil, nil, errors.Wrap(err, "get env apm telemetry")
	}
	return env, telemetry, nil
}

// GetApmTelemetryByName 按 APM 名称查询工作空间下 APM 的数据上报开关状态及关联环境。
func GetApmTelemetryByName(
	ctx context.Context,
	cli client.Client,
	workspaceID, apmName string,
) (*client.EnvApmTelemetry, error) {
	apms, err := cli.ListWorkspaceApms(ctx, workspaceID)
	if err != nil {
		return nil, errors.Wrap(err, "list workspace apms")
	}

	matched := make([]client.WorkspaceApm, 0, 1)
	for _, apm := range apms {
		if apm.Name == apmName {
			matched = append(matched, apm)
		}
	}
	switch len(matched) {
	case 0:
		return nil, errors.Errorf("APM %q not found in workspace %q", apmName, workspaceID)
	case 1:
	default:
		return nil, errors.Errorf("multiple APMs named %q found in workspace %q", apmName, workspaceID)
	}

	apm := matched[0]
	return &client.EnvApmTelemetry{
		ApmID:            apm.ApmID,
		ApmName:          apm.Name,
		MetricEnabled:    apm.MetricEnabled,
		LogEnabled:       apm.LogEnabled,
		TraceEnabled:     apm.TraceEnabled,
		ProfilingEnabled: apm.ProfilingEnabled,
		AssociatedEnvs:   apm.AssociatedEnvs,
	}, nil
}

// UpdateEnvApmTelemetry 变更环境绑定 APM 指定类型的数据上报开关。
func UpdateEnvApmTelemetry(
	ctx context.Context,
	cli client.Client,
	envID, typ string,
	enabled bool,
) (*client.UpdateEnvApmTelemetryResult, error) {
	result, err := cli.UpdateEnvApmTelemetry(ctx, envID, client.UpdateEnvApmTelemetryBody{
		Type:    typ,
		Enabled: enabled,
	})
	if err != nil {
		return nil, errors.Wrap(err, "update env apm telemetry")
	}
	return result, nil
}

// SharedApmEnvNames 返回 APM 关联的其他环境名称列表，用于提示变更影响范围。
func SharedApmEnvNames(telemetry *client.EnvApmTelemetry, currentEnvName string) []string {
	names := make([]string, 0, len(telemetry.AssociatedEnvs))
	for _, env := range telemetry.AssociatedEnvs {
		if env.EnvName == currentEnvName {
			continue
		}
		names = append(names, env.EnvName)
	}
	return names
}
