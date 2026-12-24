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

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/pkg/errors"
)

// ErrGPAConfigNotFound 应用在指定环境未配置 GPA
var ErrGPAConfigNotFound = errors.New("gpa config not found")

// GPAConfig 应用在指定环境的 GPA（自动扩缩容）配置及集群运行状态
type GPAConfig struct {
	// 配置名称（同 GPA CR 的 metadata.name）
	Name string `json:"name" yaml:"name"`
	// 所属应用 ID
	AppID string `json:"appID" yaml:"appID"`
	// 生效环境名称
	EnvName string `json:"envName" yaml:"envName"`
	// 最小副本数
	MinReplicas int32 `json:"minReplicas" yaml:"minReplicas"`
	// 最大副本数
	MaxReplicas int32 `json:"maxReplicas" yaml:"maxReplicas"`
	// 指标模式扩缩容指标列表
	Metrics []GPAMetric `json:"metrics" yaml:"metrics"`
	// 定时模式扩缩容规则列表
	TimeRanges []GPATimeRange `json:"timeRanges" yaml:"timeRanges"`
	// 利用率计算基准开关：true 时以 limits 为基准，false 时以 requests 为基准
	ComputeByLimits bool `json:"computeByLimits" yaml:"computeByLimits"`
	// 是否启用。false 时集群中不存在 GPA CR，对工作负载不生效
	Enabled bool `json:"enabled" yaml:"enabled"`
	// 创建时间
	CreatedAt string `json:"createdAt" yaml:"createdAt"`
	// 更新时间
	UpdatedAt string `json:"updatedAt" yaml:"updatedAt"`
	// 集群 GPA CR 运行状态，未启用或 CR 不存在时为 nil
	Status *GPAStatus `json:"status" yaml:"status"`
}

// GPAMetric 指标模式扩缩容的单个指标
type GPAMetric struct {
	// 指标资源类型：cpu / memory
	Resource string `json:"resource" yaml:"resource"`
	// 平均使用率阈值（百分比）
	AverageUtilization int32 `json:"averageUtilization" yaml:"averageUtilization"`
}

// GPATimeRange 定时模式扩缩容的单条规则
type GPATimeRange struct {
	// 命中时间段时的期望副本数
	DesiredReplicas int32 `json:"desiredReplicas" yaml:"desiredReplicas"`
	// 标准 5 段 Crontab 表达式
	Schedule string `json:"schedule" yaml:"schedule"`
	// 是否启用该规则
	Enabled bool `json:"enabled" yaml:"enabled"`
	// 备注说明
	Remark string `json:"remark" yaml:"remark"`
}

// GPAStatus 集群中 GPA CR 的运行状态
type GPAStatus struct {
	// 当前副本数
	CurrentReplicas int32 `json:"currentReplicas" yaml:"currentReplicas"`
	// 期望副本数
	DesiredReplicas int32 `json:"desiredReplicas" yaml:"desiredReplicas"`
	// 上次扩缩容时间（RFC3339，可能为空）
	LastScaleTime string `json:"lastScaleTime" yaml:"lastScaleTime"`
	// 扩缩容健康状态：Active / Paused / Limited / Failed / Initializing / Unknown
	Phase string `json:"phase" yaml:"phase"`
	// 所有非 True condition 的 message 汇总，全部正常时为空
	StatusMessage string `json:"statusMessage" yaml:"statusMessage"`
}

// GPAConfigRespData 获取 GPA 配置的响应数据
type GPAConfigRespData struct {
	Data *GPAConfig `json:"data"`
}

// GetAppEnvGPAConfig 获取应用在指定环境的 GPA 配置（含运行状态），未配置时返回 ErrGPAConfigNotFound
func (c *SvcBasedClient) GetAppEnvGPAConfig(ctx context.Context, appID, envName string) (*GPAConfig, error) {
	var respData GPAConfigRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/autoscaler",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "get gpa config")
	}
	if resp.StatusCode() == http.StatusNotFound {
		return nil, ErrGPAConfigNotFound
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get gpa config")
	}
	if respData.Data == nil {
		return nil, ErrGPAConfigNotFound
	}

	return respData.Data, nil
}
