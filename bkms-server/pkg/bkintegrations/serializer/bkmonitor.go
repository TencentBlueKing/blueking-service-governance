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

package serializer

import (
	"strings"
	"time"

	"github.com/samber/lo"

	bkmmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
)

// DefaultInterval 默认汇聚周期（秒）
const DefaultInterval int64 = 60

// MaxInstances 一次最多查询的实例数
const MaxInstances = 50

// DefaultRankLimit 实例排名默认取前 N 个
const DefaultRankLimit = 10

// 实例排名方向
const (
	// RankTypeTop 按排名指标平均值从高到低取前 N 个（默认）
	RankTypeTop = "top"
	// RankTypeBottom 按排名指标平均值从低到高取前 N 个
	RankTypeBottom = "bottom"
)

// --- BkMonitor URI 参数 ---

// AppEnvURIInput 路径参数
type AppEnvURIInput struct {
	AppID   string `uri:"appID" binding:"required,app_id,min=2"`
	EnvName string `uri:"envName" binding:"required,uri_slug"`
}

// EnvURIInput 路径参数
type EnvURIInput struct {
	EnvID string `uri:"envID" binding:"required,min=1"`
}

// EnvApmURIInput 路径参数
type EnvApmURIInput struct {
	EnvID string `uri:"envID" binding:"required,min=1"`
	ApmID string `uri:"apmID" binding:"required,min=1"`
}

// WorkspaceURIInput 路径参数
type WorkspaceURIInput struct {
	WorkspaceID string `uri:"workspaceID" binding:"required,workspace_id,min=1,max=27"`
}

// --- BkMonitor Output ---

// GetApmServiceNameOutput Apm 服务名称输出
type GetApmServiceNameOutput struct {
	ServiceName string `json:"serviceName"`
}

// GetApmServiceNameResp 获取 Apm 服务名称的响应
type GetApmServiceNameResp struct {
	Data *GetApmServiceNameOutput `json:"data"`
}

// ApmOutput APM 输出
type ApmOutput struct {
	ApmID            int64               `json:"apmID,string"`
	Type             string              `json:"type"`
	BkBizID          int64               `json:"bkBizID,string"`
	Token            string              `json:"token"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	Creator          string              `json:"creator"`
	CreatedAt        *time.Time          `json:"createdAt"`
	MetricReady      bool                `json:"metricReady"`
	TraceReady       bool                `json:"traceReady"`
	LogReady         bool                `json:"logReady"`
	ProfilingReady   bool                `json:"profilingReady"`
	MetricEnabled    bool                `json:"metricEnabled"`
	TraceEnabled     bool                `json:"traceEnabled"`
	LogEnabled       bool                `json:"logEnabled"`
	ProfilingEnabled bool                `json:"profilingEnabled"`
	AssociatedEnvs   []*ApmEnvInfoOutput `json:"associatedEnvs"`
}

// ApmEnvInfoOutput APM 关联环境信息输出
type ApmEnvInfoOutput struct {
	EnvID   string `json:"envID"`
	EnvName string `json:"envName"`
}

// FromModel 从领域模型填充输出字段
func (o *ApmEnvInfoOutput) FromModel(info bkmmodel.EnvInfo) *ApmEnvInfoOutput {
	if o == nil {
		return nil
	}
	*o = ApmEnvInfoOutput{
		EnvID:   info.EnvID.Hex(),
		EnvName: info.EnvName,
	}
	return o
}

// ListApmOutput APM 列表输出
type ListApmOutput struct {
	Count   int64        `json:"count,string"`
	Results []*ApmOutput `json:"results"`
}

// ListApmsResp 获取 APM 列表的响应
type ListApmsResp struct {
	Data *ListApmOutput `json:"data"`
}

// GetEnvApmOutput 环境绑定的 APM 输出
type GetEnvApmOutput struct {
	ApmID int64  `json:"apmID,string"`
	Token string `json:"token"`
	Name  string `json:"name"`
}

// FromModel 从领域模型填充输出字段
func (o *GetEnvApmOutput) FromModel(apm bkmmodel.ApmInstConfig) *GetEnvApmOutput {
	if o == nil {
		return nil
	}
	*o = GetEnvApmOutput{
		ApmID: apm.ApmID,
		Token: apm.Token,
		Name:  apm.Name,
	}
	return o
}

// GetEnvApmResp 查询环境绑定的 APM 的响应
type GetEnvApmResp struct {
	Data *GetEnvApmOutput `json:"data"`
}

// CreateEnvApmResp 为环境创建 APM 的响应
type CreateEnvApmResp struct {
	Data *ApmOutput `json:"data"`
}

// --- 环境 APM 数据上报开关 ---

// ApmTelemetryOutput 环境绑定 APM 的数据上报开关状态
type ApmTelemetryOutput struct {
	// ApmID APM ID
	ApmID int64 `json:"apmID,string"`
	// ApmName APM 名称
	ApmName string `json:"apmName"`
	// MetricEnabled 是否开启指标上报
	MetricEnabled bool `json:"metricEnabled"`
	// LogEnabled 是否开启日志上报
	LogEnabled bool `json:"logEnabled"`
	// TraceEnabled 是否开启调用链上报
	TraceEnabled bool `json:"traceEnabled"`
	// ProfilingEnabled 是否开启性能分析上报
	ProfilingEnabled bool `json:"profilingEnabled"`
	// AssociatedEnvs APM 关联的环境列表
	AssociatedEnvs []*ApmEnvInfoOutput `json:"associatedEnvs"`
}

// FromModel 从领域模型填充输出字段
func (o *ApmTelemetryOutput) FromModel(telemetry bkmmodel.ApmTelemetry) *ApmTelemetryOutput {
	if o == nil {
		return nil
	}
	*o = ApmTelemetryOutput{
		ApmID:            telemetry.ApmID,
		ApmName:          telemetry.ApmName,
		MetricEnabled:    telemetry.MetricEnabled,
		LogEnabled:       telemetry.LogEnabled,
		TraceEnabled:     telemetry.TraceEnabled,
		ProfilingEnabled: telemetry.ProfilingEnabled,
		AssociatedEnvs: lo.Map(
			telemetry.AssociatedEnvs,
			func(info bkmmodel.EnvInfo, _ int) *ApmEnvInfoOutput {
				return new(ApmEnvInfoOutput).FromModel(info)
			},
		),
	}
	return o
}

// GetEnvApmTelemetryResp 查询环境 APM 数据上报开关状态的响应
type GetEnvApmTelemetryResp struct {
	Data *ApmTelemetryOutput `json:"data"`
}

// UpdateEnvApmTelemetryInput 变更环境 APM 数据上报开关的请求参数
type UpdateEnvApmTelemetryInput struct {
	// Type 数据类型：metric | log | trace | profiling
	Type string `json:"type" binding:"required,oneof=metric log trace profiling" enums:"metric,log,trace,profiling"`
	// Enabled 目标状态：true 开启，false 停用
	Enabled *bool `json:"enabled" binding:"required"`
}

// UpdateEnvApmTelemetryOutput 变更环境 APM 数据上报开关的结果
type UpdateEnvApmTelemetryOutput struct {
	// Type 变更的数据类型
	Type string `json:"type"`
	// Enabled 目标状态
	Enabled bool `json:"enabled"`
	// Changed 是否实际调用了监控接口变更状态；已处于目标状态时为 false
	Changed bool `json:"changed"`
	// Telemetry 变更后（或当前）的数据上报开关状态
	Telemetry *ApmTelemetryOutput `json:"telemetry"`
}

// UpdateEnvApmTelemetryResp 变更环境 APM 数据上报开关的响应
type UpdateEnvApmTelemetryResp struct {
	Data *UpdateEnvApmTelemetryOutput `json:"data"`
}

// --- 实例时序指标查询 ---

// GetInstanceTimeSeriesQueryInput 实例时序指标查询的请求参数
// 返回实例 内存、cpu、io、network 数据
type GetInstanceTimeSeriesQueryInput struct {
	// Instances 实例（Pod）名称列表，过滤空白后需有 1~50 个；不校验实例是否属于该环境
	Instances []string `json:"instances"`
	// MetricKey 指定要查询的指标标识，可用值：
	//   - cpu_usage: CPU 使用量（核数）
	//   - cpu_request_usage: CPU Request 使用率
	//   - cpu_limit_usage: CPU Limit 使用率
	//   - memory_usage: 内存使用量（Working Set）
	//   - memory_request_usage: 内存 Request 使用率
	//   - memory_limit_usage: 内存 Limit 使用率
	//   - network_receive: 网络入带宽
	//   - network_transmit: 网络出带宽
	//   - disk_usage: 磁盘使用量
	MetricKey string `json:"metricKey" binding:"required,metric_key"`
	// Interval 汇聚周期（秒），最小为 60 秒
	Interval int64 `json:"interval"`
	// StartTime 开始时间（Unix 时间戳，秒）
	StartTime int64 `json:"startTime" binding:"required,min=1,ltefield=EndTime"`
	// EndTime 结束时间（Unix 时间戳，秒）
	EndTime int64 `json:"endTime" binding:"required,min=1"`
	// Method 汇聚方法，同一 Pod 内多个容器的数据如何合并，默认 sum；
	// 使用率类指标的分子与分母使用同一方法（count 时比值恒为 1）
	Method string `json:"method" binding:"omitempty,oneof=sum max min count avg" enums:"sum,max,min,count,avg"`
}

// Normalize 对输入进行值修正（过滤空白实例名称、设置默认汇聚周期与汇聚方法）
func (r *GetInstanceTimeSeriesQueryInput) Normalize() {
	r.Instances = trimInstances(r.Instances)
	// 汇聚周期不能小于 60 秒，太小的话，会产生很多数据。
	if r.Interval < DefaultInterval {
		r.Interval = DefaultInterval
	}
	if r.Method == "" {
		r.Method = string(bkmmodel.AggMethodSum)
	}
}

// --- 实例排名 ---

// RankInstancesQueryInput 实例排名的请求参数
type RankInstancesQueryInput struct {
	// Instances 候选实例（Pod）名称，过滤空白后最多 50 个；为空时在最新部署的工作负载的全部 Pod 中排名，
	// 非空时只在这批 Pod 中排名，不校验实例是否属于该环境
	Instances []string `json:"instances"`
	// Limit 取前 N 个实例，取值 1~50，默认 10
	Limit int `json:"limit" binding:"omitempty,min=1,max=50"`
	// RankBy 排名指标，默认 cpu_limit_usage：
	//   - cpu_limit_usage: CPU 使用率（用量 / limits）
	//   - memory_limit_usage: 内存使用率（Working Set / limits）
	//   - cpu_usage: CPU 用量（核数）
	//   - memory_usage: 内存用量（Working Set，字节）
	RankBy string `json:"rankBy" binding:"omitempty,oneof=cpu_limit_usage memory_limit_usage cpu_usage memory_usage" enums:"cpu_limit_usage,memory_limit_usage,cpu_usage,memory_usage"` //nolint:lll
	// RankType 排名方向：top 按排名指标平均值从高到低、bottom 从低到高，默认 top
	RankType string `json:"rankType" binding:"omitempty,oneof=top bottom" enums:"top,bottom"`
	// StartTime 排名时间范围的开始时间（Unix 时间戳，秒）
	StartTime int64 `json:"startTime" binding:"required,min=1,ltefield=EndTime"`
	// EndTime 排名时间范围的结束时间（Unix 时间戳，秒）
	EndTime int64 `json:"endTime" binding:"required,min=1"`
	// Interval 子查询步长（秒），最小为 60 秒，建议与图表汇聚周期一致
	Interval int64 `json:"interval"`
	// Method 同一 Pod 内多个容器的数据如何合并，默认 sum，建议与图表汇聚方法一致
	Method string `json:"method" binding:"omitempty,oneof=sum max min count avg" enums:"sum,max,min,count,avg"`
}

// Normalize 过滤空白实例名称，并设置默认的排名数量、指标、方向、子查询步长与汇聚方法
func (r *RankInstancesQueryInput) Normalize() {
	r.Instances = trimInstances(r.Instances)
	if r.Limit <= 0 {
		r.Limit = DefaultRankLimit
	}
	if r.RankBy == "" {
		r.RankBy = bkmmodel.DefaultRankBy
	}
	if r.RankType == "" {
		r.RankType = RankTypeTop
	}
	if r.Interval < DefaultInterval {
		r.Interval = DefaultInterval
	}
	if r.Method == "" {
		r.Method = string(bkmmodel.AggMethodSum)
	}
}

// InstanceRankOutput 实例排名结果
type InstanceRankOutput struct {
	// Instance 实例（Pod）名称
	Instance string `json:"instance"`
	// Value 排名指标在时间范围内的平均值（原始单位）
	Value float64 `json:"value"`
	// Unit 排名指标的单位：percent（0~1）、cores、bytes
	Unit string `json:"unit"`
}

// RankInstancesResp 实例排名的响应，已按 rankType 排好序
type RankInstancesResp struct {
	Data []*InstanceRankOutput `json:"data"`
}

// TimeSeriesItemStat 时序数据统计信息
type TimeSeriesItemStat struct {
	// Count 数据点计数
	// [0] 为时间戳，[1] 为值
	Count [2]float64 `json:"count"`
	// Sum 数据点求和
	Sum [2]float64 `json:"sum"`
	// Min 最小值
	Min [2]float64 `json:"min"`
	// Max 最大值
	Max [2]float64 `json:"max"`
	// Avg 平均值
	Avg [2]float64 `json:"avg"`
	// Last 最后一个数据点
	Last [2]float64 `json:"last"`
}

// TimeSeriesItem 单实例的时序数据
type TimeSeriesItem struct {
	// Instance 实例（Pod）名称
	Instance string `json:"instance"`

	// DataPoints 时序数据点列表，每个元素为 [时间戳, 值]
	DataPoints [][2]float64 `json:"dataPoints"`

	// Stat 统计信息，包含 count、sum、min、max、avg、last
	Stat *TimeSeriesItemStat `json:"stat,omitempty"`
}

// MetricTimeSeries 单指标的时序数据（含多个实例）
type MetricTimeSeries struct {
	// DisplayName 指标展示名称
	DisplayName string `json:"displayName"`

	// Unit 指标单位
	Unit string `json:"unit"`

	// Series 各实例的时序数据列表
	Series []*TimeSeriesItem `json:"series"`
}

// InstanceTimeSeriesResp 实例时序指标查询的响应
type InstanceTimeSeriesResp struct {
	// Data 指标名称 -> 时序数据的映射
	Data map[string]*MetricTimeSeries `json:"data"`
}

// DashboardOutput 仪表盘
type DashboardOutput struct {
	ID    int64  `json:"id"`
	UID   string `json:"uid"`
	Title string `json:"title"`
	URI   string `json:"uri"`
	URL   string `json:"url"`
}

// DashboardDirectoryOutput 仪表盘
type DashboardDirectoryOutput struct {
	Dashboards []*DashboardOutput `json:"dashboards"`
	ID         int64              `json:"id"`
	UID        string             `json:"uid"`
	Title      string             `json:"title"`
	URI        string             `json:"uri"`
	URL        string             `json:"url"`
}

// ListDashboardsResp 获取仪表盘列表的响应
type ListDashboardsResp struct {
	Data []*DashboardDirectoryOutput `json:"data"`
}

// trimInstances 去掉实例名称首尾空白，并丢弃空白项
func trimInstances(instances []string) []string {
	return lo.FilterMap(instances, func(inst string, _ int) (string, bool) {
		v := strings.TrimSpace(inst)
		return v, v != ""
	})
}
