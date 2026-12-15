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

// Package rollout 提供分批（灰度）发布 rollout 的状态查询与手动操作能力。
// rollout 由 app deploy update 的 rollout 块发起，本包只负责发起之后的查询与控制。
package rollout

import (
	"context"
	"log/slog"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/imagex"
)

const (
	// 部署记录状态
	statusDeploying  = "deploying"
	statusDeployed   = "deployed"
	statusRolledBack = "rolled-back"
	statusFailed     = "failed"

	// 批次状态
	phasePending      = "pending"
	phaseUpdating     = "updating"
	phaseTimedPaused  = "timed-paused"
	phaseManualPaused = "manual-paused"

	// 批次展示状态
	batchStateCompleted = "completed"
	batchStateCanceled  = "canceled"
	batchStateFailed    = "failed"

	// Pod 分类
	podClassUpdated = "updated"
	podClassPending = "pending"
	podClassUnknown = "unknown"
)

// Paused 判断分批发布是否正在等待人工继续或定时暂停。
func (s *Status) Paused() bool {
	if s.Status != statusDeploying {
		return false
	}
	return s.BatchPhase == phaseManualPaused || s.BatchPhase == phaseTimedPaused
}

// GetStatus 查询应用环境最新部署的分批发布状态。
// 没有进行中的分批发布时返回 nil, nil。
func GetStatus(
	ctx context.Context, appID, envName, deployID string,
) (*Status, error) {
	return getStatus(ctx, client.New(), appID, envName, deployID)
}

// Operate 对最新部署的分批发布执行一次操作。
// 仅当显式传入 deployID 时才预读进度并校验归属；是否允许该操作由服务端校验。
func Operate(ctx context.Context, appID, envName, deployID, action string) error {
	return operate(ctx, client.New(), appID, envName, deployID, action)
}

// getStatus 查询分批发布状态
func getStatus(
	ctx context.Context, cli client.Client, appID, envName, deployID string,
) (*Status, error) {
	progress, err := cli.GetBatchReleaseProgress(ctx, appID, envName, "")
	if err != nil {
		return nil, errors.Wrapf(err, "get rollout progress for app %s in env %s", appID, envName)
	}
	// 没有部署记录或最新记录不是分批发布；返回空结果，由命令层给出提示。
	if progress == nil {
		return nil, nil //nolint:nilnil // 无分批发布
	}
	if deployID != "" && progress.DeployID != deployID {
		return nil, newDeployIDMismatchError(deployID, progress.DeployID)
	}

	pods, podsAvailable := listPods(ctx, cli, appID, envName, progress)
	return buildStatus(appID, envName, progress, pods, podsAvailable), nil
}

// operate 执行分批发布操作
func operate(
	ctx context.Context, cli client.Client, appID, envName, deployID, action string,
) error {
	// 可选断言：仅在用户显式提供 --deploy-id 时预读一次进度。
	if deployID != "" {
		progress, err := cli.GetBatchReleaseProgress(ctx, appID, envName, "")
		if err != nil {
			return errors.Wrapf(err, "get rollout progress for app %s in env %s", appID, envName)
		}
		if progress == nil {
			return errors.Errorf("no rollout in progress for app %s in env %s", appID, envName)
		}
		if progress.DeployID != deployID {
			return newDeployIDMismatchError(deployID, progress.DeployID)
		}
	}

	if err := cli.OperateBatchRelease(ctx, appID, envName, "", action); err != nil {
		return errors.Wrapf(err, "operate rollout %s for app %s in env %s", action, appID, envName)
	}
	return nil
}

// newDeployIDMismatchError 构造 --deploy-id 断言失败的错误。
func newDeployIDMismatchError(expected, latest string) error {
	return errors.Errorf(
		"rollout changed: expected deploy %s, latest is %s; "+
			"run 'bkms-cli app rollout status' and retry",
		expected, latest,
	)
}

// listPods 分页拉取应用实例并按工作负载 revision 分类。
// 实例列表拉取失败时仅告警，返回空分类结果。
func listPods(
	ctx context.Context, cli client.Client, appID, envName string, progress *client.BatchReleaseProgress,
) (Pods, bool) {
	pods := newPods()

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
			return newPods(), false
		}
		if resp == nil {
			return pods, true
		}

		for _, instance := range resp.Results {
			pod := Pod{
				Name:             instance.ID,
				Image:            instance.Image,
				WorkloadRevision: instance.WorkloadRevision,
			}
			switch classifyPod(instance, progress) {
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

// newPods 返回空但非 nil 的 Pod 分类结果，保证 JSON 输出为 []。
func newPods() Pods {
	return Pods{
		Updated: make([]Pod, 0),
		Pending: make([]Pod, 0),
		Unknown: make([]Pod, 0),
	}
}

// classifyPod 按工作负载 revision 分类 Pod；revision 不可用时回退到镜像比较。
func classifyPod(
	instance client.Instance, progress *client.BatchReleaseProgress,
) string {
	if progress.WorkloadUpdateRevision != "" && instance.WorkloadRevision == progress.WorkloadUpdateRevision {
		return podClassUpdated
	}
	if progress.WorkloadCurrentRevision != "" && instance.WorkloadRevision == progress.WorkloadCurrentRevision {
		return podClassPending
	}

	// instance.Image 通常是完整镜像引用，而进度里的新旧镜像是 Tag，统一提取 Tag 后再比较。
	imageTag := imagex.Tag(instance.Image)
	newImageTag := imagex.Tag(progress.NewImageTag)
	oldImageTag := imagex.Tag(progress.OldImageTag)
	if newImageTag != "" && imageTag == newImageTag {
		return podClassUpdated
	}
	if oldImageTag != "" && imageTag == oldImageTag {
		return podClassPending
	}
	return podClassUnknown
}

// buildStatus 将客户端进度转换为命令输出所需的完整状态信息。
func buildStatus(
	appID, envName string, progress *client.BatchReleaseProgress, pods Pods, podsAvailable bool,
) *Status {
	batches := buildBatchStatuses(progress)
	completedBatches := 0
	for _, batch := range batches {
		if batch.State == batchStateCompleted {
			completedBatches++
		}
	}
	summary := buildSummary(pods, completedBatches, len(progress.Batches))
	// 实例列表不可用或返回空列表时，用进度接口的聚合计数兜底，避免 summary 全为 0。
	if progress.Replicas > 0 && summary.TotalPods == 0 {
		podsAvailable = false
		summary.UpdatedPods = int(progress.UpdatedReplicas)
		summary.PendingPods = int(progress.Replicas - progress.UpdatedReplicas)
		summary.TotalPods = int(progress.Replicas)
	}

	return &Status{
		AppID:                   appID,
		EnvName:                 envName,
		DeployID:                progress.DeployID,
		State:                   overallState(progress),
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
	}
}

// buildSummary 构造摘要信息。
func buildSummary(
	pods Pods, completedBatches, totalBatches int,
) Summary {
	return Summary{
		UpdatedPods:      len(pods.Updated),
		PendingPods:      len(pods.Pending),
		TotalPods:        len(pods.Updated) + len(pods.Pending) + len(pods.Unknown),
		CompletedBatches: completedBatches,
		TotalBatches:     totalBatches,
	}
}

// overallState 返回终态状态或当前批次状态。
func overallState(progress *client.BatchReleaseProgress) string {
	if progress.Status != "" && progress.Status != statusDeploying {
		return progress.Status
	}
	if progress.BatchPhase != "" {
		return progress.BatchPhase
	}
	return phasePending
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

// buildBatchStatuses 基于策略快照与当前进度生成批次展示状态。
func buildBatchStatuses(progress *client.BatchReleaseProgress) []BatchStatus {
	batches := make([]BatchStatus, 0, len(progress.Batches))
	currentIndex := int64(-1)
	if progress.CurrentBatchIndex != nil {
		currentIndex = *progress.CurrentBatchIndex
	}

	for index, batch := range progress.Batches {
		batches = append(batches, BatchStatus{
			Index:        index,
			Target:       batch.Target,
			PauseMode:    batch.PauseMode,
			PauseSeconds: batch.PauseSeconds,
			State:        batchState(progress, index),
			Current:      int64(index) == currentIndex,
		})
	}
	return batches
}

// batchState 计算单个批次的展示状态。
func batchState(progress *client.BatchReleaseProgress, index int) string {
	switch progress.Status {
	case statusDeployed:
		return batchStateCompleted
	case statusRolledBack:
		return batchStateCanceled
	}

	currentIndex := -1
	if progress.CurrentBatchIndex != nil {
		currentIndex = int(*progress.CurrentBatchIndex)
	}

	switch {
	case currentIndex < 0:
		if progress.Status == statusFailed {
			return batchStateFailed
		}
		return phasePending
	case index < currentIndex:
		return batchStateCompleted
	case index == currentIndex:
		if progress.Status == statusFailed {
			return batchStateFailed
		}
		if progress.BatchPhase != "" {
			return progress.BatchPhase
		}
		return phasePending
	default:
		return phasePending
	}
}
