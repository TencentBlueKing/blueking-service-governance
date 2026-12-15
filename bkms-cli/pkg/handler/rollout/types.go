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

package rollout

import "time"

// BatchStatus 批次展示状态，TARGET/PAUSE 直接取自策略快照，CLI 侧不做换算比例。
type BatchStatus struct {
	// Index 批次序号，从 0 开始
	Index int `json:"index" yaml:"index"`
	// Target 本批"累计更新到"的实例数或百分比（策略快照）
	Target string `json:"target" yaml:"target"`
	// PauseMode 本批完成后的暂停方式（策略快照）
	PauseMode string `json:"pauseMode" yaml:"pauseMode"`
	// PauseSeconds 定时暂停时长（秒）
	PauseSeconds int `json:"pauseSeconds" yaml:"pauseSeconds"`
	// State 批次状态：completed / pending / updating / timed-paused / manual-paused / canceled / failed
	State string `json:"state" yaml:"state"`
	// Current 是否为当前批次
	Current bool `json:"current" yaml:"current"`
}

// Pod 分批发布中的 Pod 状态。
type Pod struct {
	// Name Pod 名称
	Name string `json:"name" yaml:"name"`
	// Image 镜像
	Image string `json:"image" yaml:"image"`
	// WorkloadRevision 实例对应工作负载的 revision
	WorkloadRevision string `json:"workloadRevision" yaml:"workloadRevision"`
}

// Pods Pod 分类结果，分别对应已更新、待更新与无法判断的实例。
type Pods struct {
	// Updated 已更新为新版本的 Pod
	Updated []Pod `json:"updated" yaml:"updated"`
	// Pending 尚未更新的 Pod
	Pending []Pod `json:"pending" yaml:"pending"`
	// Unknown 无法判断版本的 Pod
	Unknown []Pod `json:"unknown" yaml:"unknown"`
}

// Summary 分批发布摘要。
type Summary struct {
	// UpdatedPods 已更新 Pod 数
	UpdatedPods int `json:"updatedPods" yaml:"updatedPods"`
	// PendingPods 待更新 Pod 数
	PendingPods int `json:"pendingPods" yaml:"pendingPods"`
	// TotalPods Pod 总数
	TotalPods int `json:"totalPods" yaml:"totalPods"`
	// CompletedBatches 已完成批次数
	CompletedBatches int `json:"completedBatches" yaml:"completedBatches"`
	// TotalBatches 批次总数
	TotalBatches int `json:"totalBatches" yaml:"totalBatches"`
}

// Status 分批发布的最新状态快照。
type Status struct {
	// AppID 应用 ID，仅用于可读输出
	AppID string `json:"-" yaml:"-"`
	// EnvName 环境名称，仅用于可读输出
	EnvName string `json:"-" yaml:"-"`
	// DeployID 部署记录 ID
	DeployID string `json:"deployID" yaml:"deployID"`
	// State 终态状态或当前批次状态
	State string `json:"state" yaml:"state"`
	// Status 部署记录状态
	Status string `json:"status" yaml:"status"`
	// BatchPhase 当前批次状态
	BatchPhase string `json:"batchPhase" yaml:"batchPhase"`
	// RolloutPhase Rollout 原始 phase
	RolloutPhase string `json:"rolloutPhase" yaml:"rolloutPhase"`
	// CurrentBatchIndex 当前批次序号，从 0 开始，nil 表示无当前批次
	CurrentBatchIndex *int64 `json:"currentBatchIndex" yaml:"currentBatchIndex"`
	// CurrentBatchNumber 当前批次编号，从 1 开始，nil 表示无当前批次
	CurrentBatchNumber *int64 `json:"currentBatchNumber" yaml:"currentBatchNumber"`
	// BatchCount 批次总数
	BatchCount int `json:"batchCount" yaml:"batchCount"`
	// StrategyID 策略 ID（快照）
	StrategyID string `json:"strategyID" yaml:"strategyID"`
	// StrategyName 策略名称（快照）
	StrategyName string `json:"strategyName" yaml:"strategyName"`
	// Batches 批次列表
	Batches []BatchStatus `json:"batches" yaml:"batches"`
	// Pods 分类是展示增强，实例列表失败时保留聚合进度并标记 unavailable。
	Pods Pods `json:"pods" yaml:"pods"`
	// PodsAvailable 实例列表是否成功，false 时 Pods 列表不可用
	PodsAvailable bool `json:"-" yaml:"-"`
	// Summary 汇总信息
	Summary Summary `json:"summary" yaml:"summary"`
	// OldImageTag 旧镜像标签
	OldImageTag string `json:"oldImageTag" yaml:"oldImageTag"`
	// NewImageTag 新镜像标签
	NewImageTag string `json:"newImageTag" yaml:"newImageTag"`
	// Message Rollout 提示信息
	Message string `json:"message" yaml:"message"`
	// PauseStartTime 当前批次暂停开始时间
	PauseStartTime *time.Time `json:"pauseStartTime" yaml:"pauseStartTime"`
	// WorkloadUpdateRevision 新版本工作负载 revision
	WorkloadUpdateRevision string `json:"workloadUpdateRevision" yaml:"workloadUpdateRevision"`
	// WorkloadCurrentRevision 旧版本工作负载 revision
	WorkloadCurrentRevision string `json:"workloadCurrentRevision" yaml:"workloadCurrentRevision"`

	// UpdatedReplicas 已更新实例数，仅用于可读输出
	UpdatedReplicas int32 `json:"-" yaml:"-"`
	// Replicas 总实例数，仅用于可读输出
	Replicas int32 `json:"-" yaml:"-"`
}
