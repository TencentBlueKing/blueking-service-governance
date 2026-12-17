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
	"context"
	"time"

	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/clusteraddon"
	deploypkg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	releasestrategyserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy/serializer"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/envvarrefs"
)

// AppEnvURIInput contains app and env path parameters.
type AppEnvURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
	// 部署环境名称
	EnvName string `uri:"envName" binding:"required,uri_slug"`
}

// DeployPreCheckOutput is the response body for a tRPC / TAF deployment pre-check.
type DeployPreCheckOutput struct {
	UndefinedVars []UndefinedEnvVarOutput `json:"undefinedVars"`
	// 缺失的必选集群组件标识及展示名
	MissingRequiredClusterAddons []ClusterAddonReferenceOutput `json:"missingRequiredClusterAddons"`
	// 环境与其他环境共用命名空间时不支持使用组件，列出应用在该环境下生效的组件名；非空时不能部署
	UnsupportedComponents []string `json:"unsupportedComponents"`
}

// ClusterAddonReferenceOutput 包含用于关联组件的稳定标识和展示名。
type ClusterAddonReferenceOutput struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

// UndefinedEnvVarOutput contains one referenced but undefined env var.
type UndefinedEnvVarOutput struct {
	Key     string                        `json:"key"`
	Sources []EnvVarReferenceSourceOutput `json:"sources"`
}

// EnvVarReferenceSourceOutput identifies one configuration source.
type EnvVarReferenceSourceOutput struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// FromModel converts a domain pre-check result to an API output.
func (o *DeployPreCheckOutput) FromModel(result *deploypkg.DeployPreCheckResult) *DeployPreCheckOutput {
	*o = DeployPreCheckOutput{
		UndefinedVars: lo.Map(
			result.UndefinedVars,
			func(item envvarrefs.UndefinedEnvVar, _ int) UndefinedEnvVarOutput {
				return UndefinedEnvVarOutput{
					Key: item.Key,
					Sources: lo.Map(
						item.Sources,
						func(source envvarrefs.Source, _ int) EnvVarReferenceSourceOutput {
							return EnvVarReferenceSourceOutput{
								Type: string(source.Type),
								Name: source.Name,
							}
						},
					),
				}
			},
		),
		MissingRequiredClusterAddons: lo.Map(
			result.MissingRequiredClusterAddons,
			func(addon clusteraddon.AddonReference, _ int) ClusterAddonReferenceOutput {
				return ClusterAddonReferenceOutput{Name: addon.Name, DisplayName: addon.DisplayName}
			},
		),
		UnsupportedComponents: lo.CoalesceSliceOrEmpty(result.UnsupportedComponents),
	}
	return o
}

// DeployURIInput contains app, env and deploy path parameters.
type DeployURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
	// 部署环境名称
	EnvName string `uri:"envName" binding:"required,uri_slug"`
	// 部署记录 ID
	DeployID string `uri:"deployID" binding:"required"`
}

// ResourceSnapshotURIInput contains resource snapshot path parameters.
type ResourceSnapshotURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
	// 部署环境名称
	EnvName string `uri:"envName" binding:"required,uri_slug"`
	// 部署记录 ID
	DeployID string `uri:"deployID" binding:"required"`
	// 快照 ID
	SnapshotID string `uri:"snapshotID" binding:"required"`
}

// ListAppModelDeployRecordsInput contains query parameters for listing deploy records.
type ListAppModelDeployRecordsInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `form:"trafficLaneName"`
	// 构建配置 ID，空字符串表示不筛选
	BuildConfigID string `form:"buildConfigID"`
	// 搜索关键字
	Keyword string `form:"keyword"`
	// 分页页码
	Page int64 `form:"page" binding:"required,gte=1"`
	// 分页大小
	PageSize int64 `form:"pageSize" binding:"required,oneof=1 5 10 20 50 100"`
}

// CreateAppModelDeployInput contains the request body for creating a deploy.
type CreateAppModelDeployInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `json:"trafficLaneName"`
	// 部署的镜像版本
	ImageTag string `json:"imageTag" binding:"required"`
	// 副本数量；不传时保持当前副本数：工作负载已存在时沿用集群中的副本数，否则使用环境生效规格中的副本数。
	// 环境启用自动扩缩容（GPA）时，副本数由 GPA 管理，传入的值可能被忽略
	Replicas *int32 `json:"replicas" binding:"omitempty,gte=1"`
	// 发布策略 ID：指定时按该策略分批更新实例（仅支持非联邦集群），不指定时一次更新全部实例
	ReleaseStrategyID string `json:"releaseStrategyID"`
}

// DeleteAppModelDeployInput contains query parameters for deleting a deploy.
type DeleteAppModelDeployInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `form:"trafficLaneName"`
}

// GetLatestAppModelDeployStatusInput contains query parameters for latest deploy status.
type GetLatestAppModelDeployStatusInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `form:"trafficLaneName"`
}

// ListAppModelResourceSnapshotsInput contains query parameters for listing resource snapshots.
type ListAppModelResourceSnapshotsInput struct {
	// 分页页码
	Page int64 `form:"page" binding:"required,gte=1"`
	// 分页大小
	PageSize int64 `form:"pageSize" binding:"required,oneof=1 5 10 20 50 100"`
}

// ListAppModelDeployRecordsOutput is the response body for deploy records.
type ListAppModelDeployRecordsOutput struct {
	Data PaginatedAppModelDeployRecordsOutputObjs `json:"data"`
}

// PaginatedAppModelDeployRecordsOutputObjs contains paginated deploy records.
type PaginatedAppModelDeployRecordsOutputObjs struct {
	Count   int64                            `json:"count,string"`
	Results []*AppModelDeployRecordOutputObj `json:"results"`
}

// AppModelDeployRecordOutputObj contains one AppModel deploy record.
type AppModelDeployRecordOutputObj struct {
	ID        string `json:"id"`
	ClusterID string `json:"clusterID"`
	Namespace string `json:"namespace"`
	ImageTag  string `json:"imageTag"`
	// BuildConfigID 关联的构建配置 ID，未关联时为空字符串
	BuildConfigID string `json:"buildConfigID"`
	// BuildConfigName 关联配置的当前名称（含已软删除配置），文档不存在或未关联时为空字符串
	BuildConfigName string `json:"buildConfigName"`
	// 兼容字段：供前端迁移期使用，待前端全部改用 deploySource 后删除。
	IsBuildAutoDeploy bool `json:"isBuildAutoDeploy"`
	// 部署来源：directDeploy 直接部署 / buildAutoDeploy 构建+部署 / crossEnvDeploy 跨环境部署
	DeploySource string `json:"deploySource"`
	// 代码来源类型 branch / tag / commit；历史记录为 branch
	RevisionType string `json:"revisionType"`
	// 分支名、Tag 名或 CommitID（仅构建+部署记录返回）
	Revision string `json:"revision"`
	// 兼容字段：仅 revisionType 为 branch 时返回
	Branch string `json:"branch"`
	// Commit ID（仅构建+部署记录返回）
	CommitID string `json:"commitID"`
	Replicas int32  `json:"replicas"`
	// 发布方式：all 一次更新全部 / canary 分批发布
	ReleaseMode string `json:"releaseMode"`
	// 分批发布时发起时的策略名称（快照），一次更新全部时为空
	ReleaseStrategyName string `json:"releaseStrategyName"`
	// 本次部署的主工作负载类型（GameDeployment 或 Deployment）
	WorkloadKind string    `json:"workloadKind"`
	Message      string    `json:"message"`
	Status       string    `json:"status"`
	Operator     string    `json:"operator"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// FromModel converts an AppModel deploy record to output.
func (o *AppModelDeployRecordOutputObj) FromModel(
	ctx context.Context,
	record appmodeldeploy.Record,
) *AppModelDeployRecordOutputObj {
	o.ID = record.ID.Hex()
	o.ClusterID = record.ClusterID
	o.Namespace = record.Namespace
	o.ImageTag = record.ImageTag
	o.BuildConfigID = buildConfigIDString(record.BuildConfigID)
	o.IsBuildAutoDeploy = false
	// 对于未显式写入 deploySource 的历史/直接部署记录，默认按 directDeploy 返回；
	// 当 Extras 中标记为 buildAutoDeploy 时，再补充修订和 commitID。
	// 历史记录只有 buildBranch，按分支还原
	o.DeploySource = appmodeldeploy.DeploySourceDirectDeploy
	switch record.Extras[appmodeldeploy.ExtraKeyDeploySource] {
	case appmodeldeploy.DeploySourceCrossEnvDeploy:
		o.DeploySource = appmodeldeploy.DeploySourceCrossEnvDeploy
	case appmodeldeploy.DeploySourceBuildAutoDeploy:
		o.IsBuildAutoDeploy = true
		o.DeploySource = appmodeldeploy.DeploySourceBuildAutoDeploy
		rev := revision.Presented(
			record.Extras[appmodeldeploy.ExtraKeyBuildRevisionType],
			record.Extras[appmodeldeploy.ExtraKeyBuildRevision],
			record.Extras[appmodeldeploy.ExtraKeyBuildBranch],
		)
		o.RevisionType = string(rev.Type)
		o.Revision = rev.Value
		o.Branch = rev.LegacyBranch()
		o.CommitID = record.Extras[appmodeldeploy.ExtraKeyBuildCommitID]
	}
	o.Replicas = record.Replicas
	o.ReleaseMode = string(record.GetReleaseMode())
	strategy := lo.FromPtr(record.ReleaseStrategy)
	o.ReleaseStrategyName = releasestrategyserializer.StrategyDisplayName(ctx, strategy.ID, strategy.Name)
	kind, _ := record.MainWorkload()
	o.WorkloadKind = kind
	o.Message = record.Message
	o.Status = string(record.Status)
	o.Operator = record.Updater
	o.CreatedAt = record.CreatedAt
	o.UpdatedAt = record.UpdatedAt
	return o
}

func buildConfigIDString(id *bson.ObjectID) string {
	if id == nil {
		return ""
	}
	return id.Hex()
}

// GetLatestAppModelDeployStatusOutput is the response body for latest deploy status.
type GetLatestAppModelDeployStatusOutput struct {
	Data *LatestDeployStatus `json:"data"`
}

// LatestDeployStatus contains the latest AppModel deploy attempt status.
type LatestDeployStatus struct {
	Stage    string `json:"stage"`
	Status   string `json:"status"`
	Message  string `json:"message"`
	BuildID  string `json:"buildID"`
	DeployID string `json:"deployID"`
	// 兼容字段：供前端迁移期使用，待前端全部改用 deploySource 后删除。
	IsBuildAutoDeploy bool   `json:"isBuildAutoDeploy"`
	DeploySource      string `json:"deploySource"`
	// 本条记录的发布方式：all 一次更新全部 / canary 分批发布；构建记录固定为 all
	ReleaseMode string    `json:"releaseMode"`
	StartedAt   time.Time `json:"startedAt"`
	EndedAt     time.Time `json:"endedAt"`
	// 代码来源类型 branch / tag / commit；历史记录为 branch
	RevisionType string `json:"revisionType"`
	// 分支名、Tag 名或 CommitID
	Revision string `json:"revision"`
	// 兼容字段：仅 revisionType 为 branch 时返回
	Branch          string `json:"branch"`
	ImageTag        string `json:"imageTag"`
	Operator        string `json:"operator"`
	PipelineID      string `json:"pipelineID"`
	HasDeployRecord bool   `json:"hasDeployRecord"`
	// 进行中的渐进式发布的发布方式：空表示没有，canary 表示分批发布进行中（通过分批发布进度接口查询进度）。
	// 按最新部署记录计算，与本接口返回的是构建记录还是部署记录无关
	InProgressReleaseMode string `json:"inProgressReleaseMode"`
}

// FromBuildAutoDeployRecord converts a build auto deploy record to latest status output.
func (o *LatestDeployStatus) FromBuildAutoDeployRecord(record *autodeploy.Record) *LatestDeployStatus {
	o.Stage = string(record.Stage)
	o.Status = record.Status
	o.Message = record.Message
	o.BuildID = record.BuildID
	o.DeployID = record.DeployID
	o.IsBuildAutoDeploy = true
	o.DeploySource = appmodeldeploy.DeploySourceBuildAutoDeploy
	o.ReleaseMode = string(appmodeldeploy.ReleaseModeAll)
	o.StartedAt = record.StartedAt
	o.EndedAt = record.EndedAt
	// 历史记录只有 Branch，按分支还原，避免把 Tag / Commit 再写回 branch
	rev := revision.Presented(record.RevisionType, record.Revision, record.Branch)
	o.RevisionType = string(rev.Type)
	o.Revision = rev.Value
	o.Branch = rev.LegacyBranch()
	o.ImageTag = record.ImageTag
	o.Operator = record.Operator
	o.PipelineID = record.PipelineID
	return o
}

// FromDeployRecord converts an AppModel deploy record to latest status output.
func (o *LatestDeployStatus) FromDeployRecord(record *appmodeldeploy.Record) *LatestDeployStatus {
	o.Stage = string(autodeploy.StageDeploy)
	o.Status = string(record.Status)
	o.Message = record.Message
	o.DeployID = record.ID.Hex()
	o.IsBuildAutoDeploy = false
	o.DeploySource = appmodeldeploy.DeploySourceDirectDeploy
	o.ReleaseMode = string(record.GetReleaseMode())
	o.StartedAt = record.StartedAt
	o.EndedAt = record.EndedAt
	return o
}

// GetBatchReleaseProgressInput contains query parameters for batch release progress.
type GetBatchReleaseProgressInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `form:"trafficLaneName"`
}

// OperateBatchReleaseInput contains the request body for a batch release manual action.
type OperateBatchReleaseInput struct {
	// 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `json:"trafficLaneName"`
	// 手动操作：continue 继续发布 / pause 暂停 / backward 回退上一批 / skip 跳过剩余批次 / rollback 回滚
	Action batchrelease.Action `json:"action" binding:"required,oneof=continue pause backward skip rollback"`
}

// GetBatchReleaseProgressOutput is the response body for batch release progress.
type GetBatchReleaseProgressOutput struct {
	// 最新部署记录的分批发布进度；没有部署记录或最新记录不是分批发布时为 null
	Data *BatchReleaseProgressOutputObj `json:"data"`
}

// BatchReleaseProgressOutputObj contains the batch release progress of a deploy record.
type BatchReleaseProgressOutputObj struct {
	// 部署记录 ID
	DeployID string `json:"deployID"`
	// 部署记录状态：deploying 分批发布中 / deployed 已部署 / rolled-back 已回滚 / failed 等
	Status string `json:"status"`
	// 发起时的策略 ID（快照，策略之后被修改或删除不影响）
	StrategyID string `json:"strategyID"`
	// 发起时的策略名称（快照）
	StrategyName string `json:"strategyName"`
	// 下发时的批次（快照）
	Batches []releasestrategyserializer.BatchOutputObj `json:"batches"`
	// 当前批次序号，从 0 开始，-1 表示回滚；尚未进入批次或全部批次已走完时为 null
	CurrentBatchIndex *int64 `json:"currentBatchIndex"`
	// 当前批次状态：pending / updating / timed-paused / manual-paused / completed
	BatchPhase string `json:"batchPhase"`
	// Rollout 原始 phase
	RolloutPhase string `json:"rolloutPhase"`
	// Rollout 提示信息，批次出错时为出错原因
	Message string `json:"message"`
	// 当前批次暂停开始时间，未暂停时为 null
	PauseStartTime *time.Time `json:"pauseStartTime"`
	// 已更新为新版本的实例数
	UpdatedReplicas int32 `json:"updatedReplicas"`
	// 总实例数
	Replicas int32 `json:"replicas"`
	// 旧镜像标签
	OldImageTag string `json:"oldImageTag"`
	// 新镜像标签
	NewImageTag string `json:"newImageTag"`
	// 新版本：工作负载 status.updateRevision，实例 workloadRevision 与之相等即为新版本实例；尚未读到工作负载时为空
	WorkloadUpdateRevision string `json:"workloadUpdateRevision"`
	// 旧版本：工作负载 status.currentRevision；尚未读到工作负载时为空
	WorkloadCurrentRevision string `json:"workloadCurrentRevision"`
}

// FromModel converts a batch release deploy record to progress output.
// 记录尚无进度（轮询任务未写入）时，批次状态视为 pending，新镜像取部署记录的镜像
func (o *BatchReleaseProgressOutputObj) FromModel(
	ctx context.Context,
	record *appmodeldeploy.Record,
) *BatchReleaseProgressOutputObj {
	progress := lo.FromPtrOr(record.BatchProgress, appmodeldeploy.BatchProgress{
		BatchPhase:  batchrelease.BatchPhasePending,
		Replicas:    record.Replicas,
		NewImageTag: record.ImageTag,
	})
	strategy := lo.FromPtr(record.ReleaseStrategy)
	*o = BatchReleaseProgressOutputObj{
		DeployID:                record.ID.Hex(),
		Status:                  string(record.Status),
		StrategyID:              strategy.ID,
		StrategyName:            releasestrategyserializer.StrategyDisplayName(ctx, strategy.ID, strategy.Name),
		Batches:                 releasestrategyserializer.NewBatchOutputObjs(strategy.Batches),
		CurrentBatchIndex:       progress.CurrentBatchIndex,
		BatchPhase:              string(progress.BatchPhase),
		RolloutPhase:            progress.RolloutPhase,
		Message:                 progress.Message,
		PauseStartTime:          progress.PauseStartTime,
		UpdatedReplicas:         progress.UpdatedReplicas,
		Replicas:                progress.Replicas,
		OldImageTag:             progress.OldImageTag,
		NewImageTag:             progress.NewImageTag,
		WorkloadUpdateRevision:  progress.WorkloadUpdateRevision,
		WorkloadCurrentRevision: progress.WorkloadCurrentRevision,
	}
	return o
}

// ListAppModelResourceSnapshotsOutput is the response body for resource snapshots.
type ListAppModelResourceSnapshotsOutput struct {
	Data PaginatedAppModelResourceSnapshotsOutputObjs `json:"data"`
}

// PaginatedAppModelResourceSnapshotsOutputObjs contains paginated resource snapshots.
type PaginatedAppModelResourceSnapshotsOutputObjs struct {
	Count   int64                       `json:"count,string"`
	Results []*AppModelResourceSnapshot `json:"results"`
}

// GetAppModelResourceSnapshotOutput is the response body for one resource snapshot.
type GetAppModelResourceSnapshotOutput struct {
	Snapshot *AppModelResourceSnapshot `json:"snapshot"`
}

// AppModelResourceSnapshot contains one resource manifest snapshot.
type AppModelResourceSnapshot struct {
	ID          string    `json:"id"`
	APIVersion  string    `json:"apiVersion"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	IsTruncated bool      `json:"isTruncated"`
	CreatedAt   time.Time `json:"createdAt"`
	Manifest    *string   `json:"manifest,omitempty"`
}

// FromModel converts a resource snapshot to output.
func (o *AppModelResourceSnapshot) FromModel(
	snapshot appmodeldeploy.ResourceSnapshot,
	includeManifest bool,
) *AppModelResourceSnapshot {
	o.ID = snapshot.ID.Hex()
	o.APIVersion = snapshot.APIVersion
	o.Kind = snapshot.Kind
	o.Name = snapshot.Name
	o.IsTruncated = snapshot.IsTruncated
	o.CreatedAt = snapshot.CreatedAt
	if includeManifest {
		o.Manifest = &snapshot.Manifest
	}
	return o
}
