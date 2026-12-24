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

// Package gpa 提供应用环境 GPA（自动扩缩容）配置的查询与展示逻辑。
package gpa

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// Get 获取应用在指定环境的 GPA 配置，未配置时返回 (nil, nil)。
//
// 服务端在环境不存在与未配置 GPA 时均返回 404，因此仅在 404 时额外校验环境是否存在，
// 避免把环境名拼写错误误报为“未配置”。
func Get(ctx context.Context, cli client.Client, appID, envName string) (*client.GPAConfig, error) {
	cfg, err := cli.GetAppEnvGPAConfig(ctx, appID, envName)
	if err == nil {
		return cfg, nil
	}
	if !errors.Is(err, client.ErrGPAConfigNotFound) {
		return nil, err
	}

	envs, err := cli.ListAppEnvs(ctx, appID)
	if err != nil {
		return nil, errors.Wrap(err, "check environment")
	}
	for i := range envs {
		if envs[i].Name == envName {
			return nil, nil //nolint:nilnil // 环境存在但未配置 GPA，nil 表示无数据
		}
	}
	return nil, errors.Errorf("environment %q not found for app %q", envName, appID)
}

// ConfigTableRow 用于 table 展示的扁平结构体，将 GPAConfig 中的嵌套字段平级展开。
type ConfigTableRow struct {
	Name            string `json:"name" yaml:"name"`
	Enabled         bool   `json:"enabled" yaml:"enabled"`
	MinReplicas     int32  `json:"min" yaml:"min"`
	MaxReplicas     int32  `json:"max" yaml:"max"`
	ComputeByLimits bool   `json:"computeByLimits" yaml:"computeByLimits"`
	Phase           string `json:"phase" yaml:"phase"`
	// 运行状态字段用字符串表示，CR 不存在时留空而非显示 0
	CurrentReplicas string `json:"current" yaml:"current"`
	DesiredReplicas string `json:"desired" yaml:"desired"`
	LastScaleTime   string `json:"lastScaleTime" yaml:"lastScaleTime"`
	Metrics         string `json:"metrics" yaml:"metrics"`
	TimeRanges      string `json:"timeRanges" yaml:"timeRanges"`
}

// ToTableRow 将 GPAConfig 转换为 table 展示行。
func ToTableRow(cfg *client.GPAConfig) ConfigTableRow {
	row := ConfigTableRow{
		Name:            cfg.Name,
		Enabled:         cfg.Enabled,
		MinReplicas:     cfg.MinReplicas,
		MaxReplicas:     cfg.MaxReplicas,
		ComputeByLimits: cfg.ComputeByLimits,
		Metrics:         FormatMetrics(cfg.Metrics),
		TimeRanges:      FormatTimeRanges(cfg.TimeRanges),
	}
	if cfg.Status != nil {
		row.Phase = cfg.Status.Phase
		row.CurrentReplicas = strconv.Itoa(int(cfg.Status.CurrentReplicas))
		row.DesiredReplicas = strconv.Itoa(int(cfg.Status.DesiredReplicas))
		row.LastScaleTime = cfg.Status.LastScaleTime
	}
	return row
}

// FormatMetrics 将指标列表渲染为单行文本，如 "cpu:70%, memory:80%"。
func FormatMetrics(metrics []client.GPAMetric) string {
	parts := make([]string, 0, len(metrics))
	for _, m := range metrics {
		parts = append(parts, fmt.Sprintf("%s:%d%%", m.Resource, m.AverageUtilization))
	}
	return strings.Join(parts, ", ")
}

// FormatTimeRanges 将定时规则渲染为单行文本，如 "0 9 * * 1-5 => 3; 0 22 * * * => 1 (disabled)"。
// Crontab 表达式中可能含逗号，因此规则之间使用分号分隔。
func FormatTimeRanges(ranges []client.GPATimeRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		part := fmt.Sprintf("%s => %d", r.Schedule, r.DesiredReplicas)
		if !r.Enabled {
			part += " (disabled)"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "; ")
}
