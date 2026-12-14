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

package deploy

import (
	"context"
	"log/slog"
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

const (
	// 部署记录状态
	batchReleaseStatusDeploying  = "deploying"
	batchReleaseStatusDeployed   = "deployed"
	batchReleaseStatusRolledBack = "rolled-back"
	batchReleaseStatusFailed     = "failed"

	// Rollout 原始 phase
	batchReleaseRolloutPhaseRunning = "Running"

	// 批次状态
	batchReleasePhasePending      = "pending"
	batchReleasePhaseUpdating     = "updating"
	batchReleasePhaseTimedPaused  = "timed-paused"
	batchReleasePhaseManualPaused = "manual-paused"

	// 批次展示状态
	batchStateCompleted = "completed"
	batchStateCanceled  = "canceled"
	batchStateFailed    = "failed"

	// Pod 分类
	podClassUpdated = "updated"
	podClassPending = "pending"
	podClassUnknown = "unknown"

	// 内置发布策略 ID
	builtinThreeBatchStrategyID = "000000000000000000000003"
	builtinFourBatchStrategyID  = "000000000000000000000004"
	builtinFiveBatchStrategyID  = "000000000000000000000005"
)

// BatchReleaseBatchStatus 批次展示状态，TARGET/PAUSE 直接取自策略快照，不在 CLI 侧换算比例。
type BatchReleaseBatchStatus struct {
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

// BatchReleasePod 分批发布中的 Pod 状态。
type BatchReleasePod struct {
	// Name Pod 名称
	Name string `json:"name" yaml:"name"`
	// Image 镜像
	Image string `json:"image" yaml:"image"`
	// WorkloadRevision 实例对应工作负载的 revision
	WorkloadRevision string `json:"workloadRevision" yaml:"workloadRevision"`
}

// BatchReleasePods Pod 分类结果，分别对应已更新、待更新与无法判断的实例。
type BatchReleasePods struct {
	// Updated 已更新为新版本的 Pod
	Updated []BatchReleasePod `json:"updated" yaml:"updated"`
	// Pending 尚未更新的 Pod
	Pending []BatchReleasePod `json:"pending" yaml:"pending"`
	// Unknown 无法判断版本的 Pod
	Unknown []BatchReleasePod `json:"unknown" yaml:"unknown"`
}

// BatchReleaseSummary 分批发布摘要。
type BatchReleaseSummary struct {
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

// BatchReleaseStatus 分批发布的最新状态快照。
type BatchReleaseStatus struct {
	// AppID 应用 ID，仅用于人类可读输出
	AppID string `json:"-" yaml:"-"`
	// EnvName 环境名称，仅用于人类可读输出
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
	Batches []BatchReleaseBatchStatus `json:"batches" yaml:"batches"`
	// Pods 分类是展示增强，实例列表失败时保留聚合进度并标记 unavailable。
	Pods BatchReleasePods `json:"pods" yaml:"pods"`
	// PodsAvailable 实例列表是否成功，false 时 Pods 列表不可用
	PodsAvailable bool `json:"-" yaml:"-"`
	// Summary 汇总信息
	Summary BatchReleaseSummary `json:"summary" yaml:"summary"`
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

	// UpdatedReplicas 已更新实例数，仅用于人类可读输出
	UpdatedReplicas int32 `json:"-" yaml:"-"`
	// Replicas 总实例数，仅用于人类可读输出
	Replicas int32 `json:"-" yaml:"-"`
	// Actions 当前允许的操作，仅用于人类可读输出
	Actions []string `json:"-" yaml:"-"`
}

// Paused 判断分批发布是否正在等待人工继续或定时暂停。
func (s *BatchReleaseStatus) Paused() bool {
	if s.Status != batchReleaseStatusDeploying {
		return false
	}
	return s.BatchPhase == batchReleasePhaseManualPaused || s.BatchPhase == batchReleasePhaseTimedPaused
}

// StrategyKind 返回策略类型：内置策略返回 builtin，其他返回 custom。
func (s *BatchReleaseStatus) StrategyKind() string {
	switch s.StrategyID {
	case builtinThreeBatchStrategyID, builtinFourBatchStrategyID, builtinFiveBatchStrategyID:
		return "builtin"
	default:
		return "custom"
	}
}

// GetBatchReleaseStatus 查询应用环境最新部署的分批发布状态。
// 没有进行中的分批发布时返回 nil, nil。
func GetBatchReleaseStatus(
	ctx context.Context, appID, envName, deployID string,
) (*BatchReleaseStatus, error) {
	return getBatchReleaseStatus(ctx, client.New(), appID, envName, deployID)
}

// getBatchReleaseStatus 使用指定 client 查询分批发布状态，便于测试。
func getBatchReleaseStatus(
	ctx context.Context, cli client.Client, appID, envName, deployID string,
) (*BatchReleaseStatus, error) {
	progress, err := cli.GetBatchReleaseProgress(ctx, appID, envName, "")
	if err != nil {
		return nil, errors.Wrapf(err, "get batch release progress for app %s in env %s", appID, envName)
	}
	// 没有部署记录或最新记录不是分批发布：返回空结果，由命令层给出提示。
	if progress == nil {
		return nil, nil //nolint:nilnil // 无分批发布是合法的空结果
	}
	if deployID != "" && progress.DeployID != deployID {
		return nil, newDeployIDMismatchError(deployID, progress.DeployID)
	}

	pods, podsAvailable := listBatchReleasePods(ctx, cli, appID, envName, progress)
	return buildBatchReleaseStatus(appID, envName, progress, pods, podsAvailable), nil
}

// OperateBatchRelease 对最新部署的分批发布执行一次手动操作。
// 仅当显式传入 deployID 时才预读进度并校验归属，提交后不等待、不轮询。
func OperateBatchRelease(ctx context.Context, appID, envName, deployID, action string) error {
	return operateBatchRelease(ctx, client.New(), appID, envName, deployID, action)
}

// operateBatchRelease 使用指定 client 执行分批发布操作，便于测试。
func operateBatchRelease(
	ctx context.Context, cli client.Client, appID, envName, deployID, action string,
) error {
	if err := validateBatchReleaseAction(action); err != nil {
		return err
	}

	// 可选断言：仅在用户显式提供 --deploy-id 时预读一次进度。
	if deployID != "" {
		progress, err := cli.GetBatchReleaseProgress(ctx, appID, envName, "")
		if err != nil {
			return errors.Wrapf(err, "get batch release progress for app %s in env %s", appID, envName)
		}
		if progress == nil {
			return errors.Errorf("no batch release in progress for app %s in env %s", appID, envName)
		}
		if progress.DeployID != deployID {
			return newDeployIDMismatchError(deployID, progress.DeployID)
		}
	}

	if err := cli.OperateBatchRelease(ctx, appID, envName, "", action); err != nil {
		return errors.Wrapf(err, "operate batch release %s for app %s in env %s", action, appID, envName)
	}
	return nil
}

// validateBatchReleaseAction 校验操作类型。
func validateBatchReleaseAction(action string) error {
	switch action {
	case client.BatchReleaseActionContinue,
		client.BatchReleaseActionPause,
		client.BatchReleaseActionBackward,
		client.BatchReleaseActionSkip,
		client.BatchReleaseActionRollback:
		return nil
	default:
		return errors.Errorf("unknown batch release action: %q", action)
	}
}

// newDeployIDMismatchError 构造 --deploy-id 断言失败的错误。
func newDeployIDMismatchError(expected, latest string) error {
	return errors.Errorf(
		"release changed: expected deploy %s, latest is %s; "+
			"run 'bkms-cli app deploy release status' and retry",
		expected, latest,
	)
}

// listBatchReleasePods 分页拉取应用实例并按工作负载 revision 分类。
// 实例列表拉取失败时仅告警，返回空分类结果。
func listBatchReleasePods(
	ctx context.Context, cli client.Client, appID, envName string, progress *client.BatchReleaseProgress,
) (BatchReleasePods, bool) {
	pods := newBatchReleasePods()

	for page := 1; ; page++ {
		resp, err := cli.ListAppInstances(ctx, appID, envName, client.ListAppInstancesOptions{
			Page:     page,
			PageSize: client.DefaultListAppInstancesPageSize,
		})
		if err != nil {
			// 实例列表仅用于展示 Pod 分布，失败时保留进度数据并继续。
			slog.Warn(
				"failed to list instances; pod details are unavailable",
				"appID", appID,
				"envName", envName,
				"error", err.Error(),
			)
			return newBatchReleasePods(), false
		}
		if resp == nil {
			return pods, true
		}

		for _, instance := range resp.Results {
			pod := BatchReleasePod{
				Name:             instance.ID,
				Image:            instance.Image,
				WorkloadRevision: instance.WorkloadRevision,
			}
			switch classifyBatchReleasePod(instance, progress) {
			case podClassUpdated:
				pods.Updated = append(pods.Updated, pod)
			case podClassPending:
				pods.Pending = append(pods.Pending, pod)
			default:
				pods.Unknown = append(pods.Unknown, pod)
			}
		}

		// 短页表示已经是最后一页。
		if len(resp.Results) < client.DefaultListAppInstancesPageSize {
			return pods, true
		}
	}
}

// newBatchReleasePods 返回空但非 nil 的 Pod 分类结果，保证 JSON 输出为 []。
func newBatchReleasePods() BatchReleasePods {
	return BatchReleasePods{
		Updated: make([]BatchReleasePod, 0),
		Pending: make([]BatchReleasePod, 0),
		Unknown: make([]BatchReleasePod, 0),
	}
}

// classifyBatchReleasePod 按工作负载 revision 分类 Pod；revision 不可用时回退到镜像比较。
func classifyBatchReleasePod(
	instance client.Instance, progress *client.BatchReleaseProgress,
) string {
	if progress.WorkloadUpdateRevision != "" && instance.WorkloadRevision == progress.WorkloadUpdateRevision {
		return podClassUpdated
	}
	if progress.WorkloadCurrentRevision != "" && instance.WorkloadRevision == progress.WorkloadCurrentRevision {
		return podClassPending
	}
	if progress.NewImageTag != "" && instance.Image == progress.NewImageTag {
		return podClassUpdated
	}
	if progress.OldImageTag != "" && instance.Image == progress.OldImageTag {
		return podClassPending
	}
	return podClassUnknown
}

// buildBatchReleaseStatus 将客户端进度转换为命令输出所需的完整状态。
func buildBatchReleaseStatus(
	appID, envName string, progress *client.BatchReleaseProgress, pods BatchReleasePods, podsAvailable bool,
) *BatchReleaseStatus {
	batches := buildBatchReleaseBatchStatuses(progress)
	completedBatches := 0
	for _, batch := range batches {
		if batch.State == batchStateCompleted {
			completedBatches++
		}
	}
	summary := batchReleaseSummary(pods, completedBatches, len(progress.Batches))
	// 实例列表不可用或返回空列表时，用进度接口的聚合计数兜底，避免 summary 全为 0。
	if progress.Replicas > 0 && summary.TotalPods == 0 {
		podsAvailable = false
		summary.UpdatedPods = int(progress.UpdatedReplicas)
		summary.PendingPods = int(progress.Replicas - progress.UpdatedReplicas)
		summary.TotalPods = int(progress.Replicas)
	}

	return &BatchReleaseStatus{
		AppID:                   appID,
		EnvName:                 envName,
		DeployID:                progress.DeployID,
		State:                   batchReleaseState(progress),
		Status:                  progress.Status,
		BatchPhase:              progress.BatchPhase,
		RolloutPhase:            progress.RolloutPhase,
		CurrentBatchIndex:       progress.CurrentBatchIndex,
		CurrentBatchNumber:      currentBatchNumber(progress),
		BatchCount:              len(progress.Batches),
		StrategyID:              progress.StrategyID,
		StrategyName:            progress.StrategyName,
		Batches:                 batches,
		Pods:                    pods,
		PodsAvailable:           podsAvailable,
		Summary:                 summary,
		OldImageTag:             progress.OldImageTag,
		NewImageTag:             progress.NewImageTag,
		Message:                 progress.Message,
		PauseStartTime:          progress.PauseStartTime,
		WorkloadUpdateRevision:  progress.WorkloadUpdateRevision,
		WorkloadCurrentRevision: progress.WorkloadCurrentRevision,
		UpdatedReplicas:         progress.UpdatedReplicas,
		Replicas:                progress.Replicas,
		Actions:                 batchReleaseActions(progress),
	}
}

// batchReleaseSummary 构造摘要信息。
func batchReleaseSummary(
	pods BatchReleasePods, completedBatches, totalBatches int,
) BatchReleaseSummary {
	return BatchReleaseSummary{
		UpdatedPods:      len(pods.Updated),
		PendingPods:      len(pods.Pending),
		TotalPods:        len(pods.Updated) + len(pods.Pending) + len(pods.Unknown),
		CompletedBatches: completedBatches,
		TotalBatches:     totalBatches,
	}
}

// batchReleaseState 返回终态状态或当前批次状态。
func batchReleaseState(progress *client.BatchReleaseProgress) string {
	if progress.Status != "" && progress.Status != batchReleaseStatusDeploying {
		return progress.Status
	}
	if progress.BatchPhase != "" {
		return progress.BatchPhase
	}
	return batchReleasePhasePending
}

// currentBatchNumber 返回从 1 开始的当前批次编号，当前批次不存在时返回 nil。
func currentBatchNumber(progress *client.BatchReleaseProgress) *int64 {
	if progress.CurrentBatchIndex == nil {
		return nil
	}
	index := *progress.CurrentBatchIndex
	if index < 0 || index >= int64(len(progress.Batches)) {
		return nil
	}
	number := index + 1
	return &number
}

// buildBatchReleaseBatchStatuses 基于策略快照与当前进度生成批次展示状态。
func buildBatchReleaseBatchStatuses(progress *client.BatchReleaseProgress) []BatchReleaseBatchStatus {
	batches := make([]BatchReleaseBatchStatus, 0, len(progress.Batches))
	currentIndex := int64(-1)
	if progress.CurrentBatchIndex != nil {
		currentIndex = *progress.CurrentBatchIndex
	}

	for index, batch := range progress.Batches {
		batches = append(batches, BatchReleaseBatchStatus{
			Index:        index,
			Target:       batch.Target,
			PauseMode:    batch.PauseMode,
			PauseSeconds: batch.PauseSeconds,
			State:        batchReleaseBatchState(progress, index),
			Current:      int64(index) == currentIndex,
		})
	}
	return batches
}

// batchReleaseBatchState 计算单个批次的展示状态。
func batchReleaseBatchState(progress *client.BatchReleaseProgress, index int) string {
	switch progress.Status {
	case batchReleaseStatusDeployed:
		return batchStateCompleted
	case batchReleaseStatusRolledBack:
		return batchStateCanceled
	}

	currentIndex := -1
	if progress.CurrentBatchIndex != nil {
		currentIndex = int(*progress.CurrentBatchIndex)
	}

	switch {
	case currentIndex < 0:
		if progress.Status == batchReleaseStatusFailed {
			return batchStateFailed
		}
		return batchReleasePhasePending
	case index < currentIndex:
		return batchStateCompleted
	case index == currentIndex:
		if progress.Status == batchReleaseStatusFailed {
			return batchStateFailed
		}
		if progress.BatchPhase != "" {
			return progress.BatchPhase
		}
		return batchReleasePhasePending
	default:
		return batchReleasePhasePending
	}
}

// batchReleaseActions 计算当前状态下服务端允许的操作。
func batchReleaseActions(progress *client.BatchReleaseProgress) []string {
	if progress.Status != batchReleaseStatusDeploying ||
		progress.RolloutPhase != batchReleaseRolloutPhaseRunning {
		return nil
	}
	if progress.CurrentBatchIndex == nil {
		return nil
	}
	index := *progress.CurrentBatchIndex
	if index < 0 || index >= int64(len(progress.Batches)) {
		return nil
	}

	actions := make([]string, 0, 4)
	switch progress.BatchPhase {
	case batchReleasePhaseManualPaused, batchReleasePhaseTimedPaused:
		actions = append(actions, client.BatchReleaseActionContinue)
	case batchReleasePhaseUpdating, batchReleasePhasePending, "":
		actions = append(actions, client.BatchReleaseActionPause)
	default:
		return nil
	}

	if index >= 1 {
		actions = append(actions, client.BatchReleaseActionBackward)
	}
	actions = append(actions, client.BatchReleaseActionSkip, client.BatchReleaseActionRollback)
	return actions
}
