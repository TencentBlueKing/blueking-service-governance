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

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/imagex"
)

const (
	// 部署记录状态
	batchReleaseStatusDeploying  = "deploying"
	batchReleaseStatusDeployed   = "deployed"
	batchReleaseStatusRolledBack = "rolled-back"
	batchReleaseStatusFailed     = "failed"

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
)

// Paused 判断分批发布是否正在等待人工继续或定时暂停。
func (s *BatchReleaseStatus) Paused() bool {
	if s.Status != batchReleaseStatusDeploying {
		return false
	}
	return s.BatchPhase == batchReleasePhaseManualPaused || s.BatchPhase == batchReleasePhaseTimedPaused
}

// GetBatchReleaseStatus 查询应用环境最新部署的分批发布状态。
// 没有进行中的分批发布时返回 nil, nil。
func GetBatchReleaseStatus(
	ctx context.Context, appID, envName, deployID string,
) (*BatchReleaseStatus, error) {
	return getBatchReleaseStatus(ctx, client.New(), appID, envName, deployID)
}

// OperateBatchRelease 对最新部署的分批发布执行一次操作。
// 仅当显式传入 deployID 时才预读进度并校验归属；是否允许该操作由服务端校验。
func OperateBatchRelease(ctx context.Context, appID, envName, deployID, action string) error {
	return operateBatchRelease(ctx, client.New(), appID, envName, deployID, action)
}

// getBatchReleaseStatus 查询分批发布状态
func getBatchReleaseStatus(
	ctx context.Context, cli client.Client, appID, envName, deployID string,
) (*BatchReleaseStatus, error) {
	progress, err := cli.GetBatchReleaseProgress(ctx, appID, envName, "")
	if err != nil {
		return nil, errors.Wrapf(err, "get batch release progress for app %s in env %s", appID, envName)
	}
	// 没有部署记录或最新记录不是分批发布；返回空结果，由命令层给出提示。
	if progress == nil {
		return nil, nil //nolint:nilnil // 无分批发布
	}
	if deployID != "" && progress.DeployID != deployID {
		return nil, newDeployIDMismatchError(deployID, progress.DeployID)
	}

	pods, podsAvailable := listBatchReleasePods(ctx, cli, appID, envName, progress)
	return buildBatchReleaseStatus(appID, envName, progress, pods, podsAvailable), nil
}

// operateBatchRelease 执行分批发布操作
func operateBatchRelease(
	ctx context.Context, cli client.Client, appID, envName, deployID, action string,
) error {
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

// buildBatchReleaseStatus 将客户端进度转换为命令输出所需的完整状态信息。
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
