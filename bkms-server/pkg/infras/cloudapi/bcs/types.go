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

package bcs

import (
	"fmt"

	"github.com/pkg/errors"
)

// ErrProjectNotFound BCS 项目不存在
var ErrProjectNotFound = errors.New("bcs: project not found")

// apiError BCS 返回的业务错误，保留业务码用于识别项目不存在
type apiError struct {
	Code    int
	Message string
}

// Error 实现 error 接口
func (e *apiError) Error() string {
	return fmt.Sprintf("bcs api error(code=%d): %s", e.Code, e.Message)
}

// UserTokenStatusActive 有效的 Token 状态
const UserTokenStatusActive = 1

// ProjectKindK8s BCS 容器项目类型
const ProjectKindK8s = "k8s"

// CreateProjectInput 创建 BCS 项目请求
type CreateProjectInput struct {
	// ProjectID 可选，不传由 BCS 生成
	ProjectID string
	// Name 项目名，BCS 要求全局唯一，长度 2-64
	Name string
	// ProjectCode 多租户下作为 tenantProjectCode，BCS 返回的 projectCode 为 {tenantID}-{ProjectCode}
	ProjectCode string
	Kind        string
	// BusinessID 可选，仅在已有 bkCC 业务 ID 时传入
	BusinessID string
}

// Project BCS 项目信息
type Project struct {
	// ID 项目 id, 如: 01234560123456e3acc1024d6bcs44b5
	ID string
	// Code 项目 code, 如: paasv3
	Code string
	// Name 项目名称, 如: paas-v3
	Name string
	// Description 项目描述, 如: 蓝鲸开发者中心
	Description string
	// Kind 项目类型, 如: k8s/mesos
	// k8s 表示为 容器项目，如果为空则为蓝盾项目
	Kind string

	// BizID 项目关联的 cc 业务 id, 如: 398
	BizID string

	// IsOffline 项目是否启用容器服务, 和 bcs 接口参数保持命名一致
	// true: 未启用, false: 启用
	IsOffline bool
}

// ClusterNetworkSettings BCS 集群网络配置（对应 clustermanager 的 networkSettings）
type ClusterNetworkSettings struct {
	// MaxServiceNum 集群允许的最大 Service 数量
	MaxServiceNum uint32
	// ServiceIPv4CIDR 集群 Service IPv4 网段，如 172.16.0.0/16
	ServiceIPv4CIDR string
}

// Cluster BCS 集群信息
type Cluster struct {
	// ID 集群 id, 如: BCS-K8S-40001
	ID string
	// Name 集群名称, 如: 专用集群
	Name string
	// Type 集群类型, 如: virtual(虚拟), single(独立)
	Type string
	// Environment 集群环境, 如: prod
	Environment string

	// IsShared 是否共享
	IsShared bool

	// Description 集群描述, 如: 用于开发测试的集群, 勿动
	Description string

	// Status 集群状态, 如: RUNNING
	Status string

	// NetworkSettings 集群网络配置
	NetworkSettings ClusterNetworkSettings
}

// MonitorSample bcs-monitor PromQL Instant Query 单条向量采样结果
type MonitorSample struct {
	Metric map[string]string
	Value  float64
}

// MonitorError 保留监控接口返回的状态，供调用方分类处理。Detail 仅用于日志。
type MonitorError struct {
	StatusCode int
	ErrorType  string
	Detail     string
}

func (e *MonitorError) Error() string {
	return fmt.Sprintf("bcs monitor query failed: HTTP %d, type=%s, detail=%s", e.StatusCode, e.ErrorType, e.Detail)
}

// clusterOverviewResp 对应 bk-bcs 的 cluster_overview 接口，数值字段以字符串返回。
type clusterOverviewResp struct {
	Code    *int   `json:"code"`
	Message string `json:"message"`
	Data    struct {
		CPU struct {
			Total   string `json:"total"`
			Request string `json:"request"`
			Used    string `json:"used"`
		} `json:"cpu_usage"`
		Memory struct {
			Total   string `json:"total_bytes"`
			Request string `json:"request_bytes"`
			Used    string `json:"used_bytes"`
		} `json:"memory_usage"`
	} `json:"data"`
}

// ClusterOverview 集群概览中的 CPU（核）和内存（字节）。
type ClusterOverview struct {
	CPU         OverviewUsage
	MemoryBytes OverviewUsage
}

// OverviewUsage 保留 BCS 的语义，Request 是申请量，Used 是实际使用量。
type OverviewUsage struct {
	Total   float64
	Request float64
	Used    float64
}

// monitorQueryResp bcs-monitor Prometheus Instant Query 响应结构
type monitorQueryResp struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
	Data      struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// Namespace BCS 集群的命名空间信息
type Namespace struct {
	Name string
	// Status 命名空间状态, 如: Active
	Status string
}

// UserToken BCS Auth 信息
type UserToken struct {
	// Token 令牌值
	Token string
	// Status 状态, 1 表示有效
	Status int
	// ExpiredAt 过期时间, nil 表示永不过期
	ExpiredAt *string
}
