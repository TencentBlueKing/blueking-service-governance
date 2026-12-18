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

package appmodel

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload/defaults"
)

// createDeployRecord 创建部署记录
func (d *Deployer) createDeployRecord(
	ctx context.Context,
	env *bkmsenv.Environment,
	trafficLaneName string,
	image DeployImage,
	updateStrategy string,
	replicas int32,
	extras map[string]string,
	buildResult *workload.BuildResult,
	resourceKeys ResourceKeys,
	strategy *releasestrategy.ReleaseStrategy,
) (string, error) {
	timeNow := time.Now()
	operator := auth.MustGetUser(ctx).ID
	releaseMode := ReleaseModeAll
	var strategySnapshot *ReleaseStrategySnapshot
	var progress *BatchProgress
	if strategy != nil {
		releaseMode = ReleaseModeCanary
		strategySnapshot = &ReleaseStrategySnapshot{
			ID:      strategy.ID.Hex(),
			Name:    strategy.Name,
			Batches: strategy.Batches,
		}
		oldImageTag, err := d.getRunningImageTag(ctx, env.Name, trafficLaneName)
		if err != nil {
			return "", err
		}
		progress = &BatchProgress{
			BatchPhase:  batchrelease.BatchPhasePending,
			Replicas:    replicas,
			OldImageTag: oldImageTag,
			NewImageTag: image.tag,
		}
	}
	record := Record{
		WorkspaceID:      d.app.WorkspaceID,
		AppID:            d.app.ID,
		EnvName:          env.Name,
		TrafficLaneName:  trafficLaneName,
		ClusterID:        env.Cluster.ClusterID,
		Namespace:        env.Cluster.Namespace,
		ImageTag:         image.tag,
		ImagePullCfgHash: image.pullCfgHash,
		UpdateStrategy:   updateStrategy,
		Replicas:         replicas,
		DeletionCost:     defaults.PodDeletionCost,
		LabelSelector:    buildResult.Selector(),
		WorkloadKind:     buildResult.WorkloadKind,
		ResourceKeys:     resourceKeys,
		ReleaseMode:      releaseMode,
		ReleaseStrategy:  strategySnapshot,
		BatchProgress:    progress,
		Message:          "",
		Status:           StatusDeploying,
		Extras:           extras,
		Creator:          operator,
		Updater:          operator,
		StartedAt:        timeNow,
		CreatedAt:        timeNow,
		UpdatedAt:        timeNow,
	}
	// 创建部署记录
	if err := store.Of(d.db, RecordMeta).Create(ctx, &record); err != nil {
		return "", errors.Wrapf(err, "create deploy record")
	}
	return record.ID.Hex(), nil
}

// getRunningImageTag 返回环境 / 泳道中旧版本实例正在使用的镜像标签
func (d *Deployer) getRunningImageTag(ctx context.Context, envName, trafficLaneName string) (string, error) {
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName, StatusDeployed)
	if errors.Is(err, ErrDeployRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.Wrap(err, "get latest deployed record")
	}
	return record.ImageTag, nil
}

// createInstancesUpdateRecord 为全量实例更新创建部署记录
// 全量更新无论采用何种更新策略（RollingUpdate / InplaceUpdate），都视为一次部署，需写入部署记录；
// 除镜像 Tag、更新策略、副本数外，其余部署信息均沿用当前部署记录；
// 不继承当前记录的 Extras，只按 deploySource 标记来源
func (d *Deployer) createInstancesUpdateRecord(
	ctx context.Context,
	base *Record,
	imageTag, updateStrategy string,
	replicas int32,
	deploySource string,
) (string, error) {
	timeNow := time.Now()
	operator := auth.MustGetUser(ctx).ID
	record := Record{
		WorkspaceID:      base.WorkspaceID,
		AppID:            base.AppID,
		EnvName:          base.EnvName,
		TrafficLaneName:  base.TrafficLaneName,
		ClusterID:        base.ClusterID,
		Namespace:        base.Namespace,
		ImageTag:         imageTag,
		ImagePullCfgHash: base.ImagePullCfgHash,
		UpdateStrategy:   updateStrategy,
		Replicas:         replicas,
		DeletionCost:     base.DeletionCost,
		LabelSelector:    base.LabelSelector,
		WorkloadKind:     base.WorkloadKind,
		ResourceKeys:     base.ResourceKeys,
		Extras:           NewDeployExtras(deploySource, nil),
		Message:          "",
		Status:           StatusDeploying,
		Creator:          operator,
		Updater:          operator,
		StartedAt:        timeNow,
		CreatedAt:        timeNow,
		UpdatedAt:        timeNow,
	}
	if err := store.Of(d.db, RecordMeta).Create(ctx, &record); err != nil {
		return "", errors.Wrapf(err, "create deploy record based on %s", base.ID.Hex())
	}
	return record.ID.Hex(), nil
}

// markRecordFailed 将部署记录标记为失败，cause 作为失败信息；标记失败只打日志。
// 部署可能正是因 ctx 取消而失败，标记时不能随之取消，否则记录会一直停留在部署中
func (d *Deployer) markRecordFailed(ctx context.Context, deployID string, cause error) {
	ctx = context.WithoutCancel(ctx)
	record, err := GetRecord(ctx, d.db, d.app.ID, deployID)
	if err != nil {
		log.Errorf(ctx, "mark record failed: get deploy record %s: %v", deployID, err)
		return
	}
	record.Status = StatusFailed
	record.Message = cause.Error()
	record.EndedAt = time.Now()
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		log.Errorf(ctx, "mark record failed: update deploy record %s: %v", deployID, err)
	}
}

func (d *Deployer) syncBuildAutoDeployStatus(ctx context.Context, record *Record) error {
	if record == nil {
		return nil
	}
	operator, err := autodeploy.NewOperator(d.db)
	if err != nil {
		return errors.Wrap(err, "init build auto deploy operator")
	}
	patch := autodeploy.StatusPatch{
		Stage:   autodeploy.StageDeploy,
		Status:  string(record.Status),
		Message: record.Message,
	}
	if record.Status.IsStable() {
		endedAt := record.EndedAt
		patch.EndedAt = &endedAt
	}
	err = operator.UpdateStatus(ctx, autodeploy.Locator{
		AppID:    d.app.ID,
		DeployID: record.ID.Hex(),
	}, patch)
	if err != nil && !errors.Is(err, autodeploy.ErrRecordNotFound) {
		return errors.Wrap(err, "update build auto deploy record")
	}
	return nil
}

// sortRecord 返回按创建时间由新到旧排序的 record
func sortRecord(records []Record) []Record {
	sorted := slices.Clone(records)
	slices.SortStableFunc(sorted, func(a, b Record) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	return sorted
}
