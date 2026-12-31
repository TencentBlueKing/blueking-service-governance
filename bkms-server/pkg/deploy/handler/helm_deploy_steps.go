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

// Package handler 包含部署相关 Gin API 的 handler。
package handler

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/pkg/errors"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	deploypkg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	networkingdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/networking"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/secret"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/helm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	appnetworking "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/networking"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/topology"
)

// attachHelmDeployRecordsValues 给部署记录添加 Values 相关信息。
//
// 通过 Helm SDK History action 获取 Release 历史，受 Helm 存储限制，历史久远的数据不支持。
func (h *Handler) attachHelmDeployRecordsValues(
	ctx context.Context,
	app *bkmsapp.Application,
	envName string,
	trafficLaneName string,
	records []*serializer.HelmDeployRecordOutputObj,
) error {
	// 1. 获取部署环境信息
	env, err := store.Of(h.registry.DB, bkmsenv.EnvMeta).
		Get(ctx, bkmsenv.AppEnvByName(app.WorkspaceID, app.ID, envName))
	if err != nil {
		return errors.Wrapf(err, "get workspace %s env %s", app.WorkspaceID, envName)
	}
	// 2. 获取 Release Record 列表
	releases, err := helmdeploy.ListHelmReleases(ctx, app, env, trafficLaneName)
	if err != nil {
		deployInfo := genDeployInfo(app.WorkspaceID, app.ID, envName, trafficLaneName)
		return errors.Wrapf(err, "list helm releases for deploy %s", deployInfo)
	}
	// 3. 构建 Revision -> Values 的映射以便后续查询
	revisionValuesMap := map[string]string{}
	for _, rel := range releases {
		key := strings.Join([]string{rel.Chart, rel.ChartVersion, rel.Revision}, ":")
		revisionValuesMap[key] = rel.Values
	}
	// 4. 将 Values 信息添加到部署记录中
	for _, record := range records {
		key := strings.Join([]string{record.ChartName, record.ChartVersion, record.Revision}, ":")
		if values, ok := revisionValuesMap[key]; ok {
			record.Values = values
			// 按时间倒序遍历，如果版本 Values 已经关联，不能再次被关联
			// 目的是防止 Release 卸载重装后，旧部署拿的新的 Values 作展示
			delete(revisionValuesMap, key)
		}
	}
	return nil
}

// execHelmAppDeploySteps 执行 Helm 应用部署相关步骤，返回部署记录 ID。
func (h *Handler) execHelmAppDeploySteps(
	ctx context.Context,
	app *bkmsapp.Application,
	env *bkmsenv.Environment,
	trafficLaneName string,
	chartVersion string,
	valuesFileID string,
	imageTag string,
) (string, error) {
	deployInfo := genDeployInfo(app.WorkspaceID, app.ID, env.Name, trafficLaneName)
	// 1. 部署前检查
	if err := deploypkg.NewPreDeployChecker(h.registry.DB, h.newSnapshotService()).
		Do(ctx, &deploypkg.PreDeployCheckParams{
			WorkspaceID:     app.WorkspaceID,
			EnvName:         env.Name,
			TrafficLaneName: trafficLaneName,
			AppType:         app.Type,
			AppID:           app.ID,
			ImageTag:        imageTag,
		}); err != nil {
		return "", errors.Wrapf(err, "pre deploy check %s", deployInfo)
	}
	// 登记须晚于部署前检查，早于下发资源（集群中有应用资源时环境不能被删除）
	deploypkg.TrackEnvAddApp(ctx, h.registry.DB, app.WorkspaceID, env.Name, app.ID)

	// 2. 确保部署环境存在相应的 ImagePullSecret
	buildCfg, err := imagebuild.GetAppBuildConfig(ctx, h.registry.DB, app.ID)
	if err != nil {
		return "", errors.Wrapf(err, "get build config for %s", deployInfo)
	}
	if err = secret.NewImagePullSecretSyncer(h.registry.DB, env, app.ID, buildCfg).Sync(ctx); err != nil {
		return "", errors.Wrapf(err, "ensure image pull secret for %s", deployInfo)
	}

	// 3. 同步 app services 到集群中
	services, err := store.Of(h.registry.DB, appnetworking.ServiceMeta).List(
		ctx, appnetworking.ByApp(app.ID), store.Desc("createdAt"),
	)
	if err != nil {
		return "", errors.Wrapf(err, "list app services for %s", deployInfo)
	}
	syncer, err := networkingdeploy.NewServiceSyncer(ctx, env)
	if err != nil {
		return "", errors.Wrapf(err, "create service syncer for %s", deployInfo)
	}
	if err = syncer.Sync(ctx, app.ID, services); err != nil {
		return "", errors.Wrapf(err, "sync app services for %s", deployInfo)
	}

	// 4. 使用指定版本的 Chart 进行部署（通过 Helm SDK 直接部署，无需 Chart 转存）
	envVarsReader := envvars.NewUnifiedEnvVarsReader(
		h.registry.DB,
		h.registry.AppDepsVarReader,
		h.registry.PolarisVarReader,
	)
	startedAt := time.Now()
	release, deployErr := helmdeploy.UpgradeOrInstallHelmChart(
		ctx,
		h.registry.DB,
		envVarsReader,
		app,
		env,
		trafficLaneName,
		chartVersion,
		valuesFileID,
		imageTag,
	)
	if deployErr != nil && release == nil {
		return "", errors.Wrapf(deployErr, "deploy chart for %s", deployInfo)
	}

	// 5. 创建部署记录
	timeNow := time.Now()
	record := helmdeploy.Record{
		WorkspaceID:     app.WorkspaceID,
		AppID:           app.ID,
		EnvName:         env.Name,
		TrafficLaneName: trafficLaneName,
		Revision:        release.Revision,
		ProjectCode:     release.ProjectCode,
		ClusterID:       release.ClusterID,
		Namespace:       release.Namespace,
		ReleaseName:     release.Name,
		ChartName:       release.Chart,
		ChartVersion:    chartVersion,
		ValuesFileID:    valuesFileID,
		ImageTag:        imageTag,
		Status:          helm.StatusUnknown,
		Operator:        auth.MustGetUser(ctx).ID,
		StartedAt:       timeNow,
		CreatedAt:       timeNow,
		UpdatedAt:       timeNow,
	}

	// Helm 已经写入失败版本，即使请求取消也要保存失败记录
	if deployErr != nil {
		record.Status = helm.StatusFailed
		record.Message = cmp.Or(release.Message, deployErr.Error())
		record.StartedAt = startedAt
		record.EndedAt = timeNow
		ctx = context.WithoutCancel(ctx)
	}

	if err := h.helmRecords().Create(ctx, &record); err != nil {
		return "", errors.Wrapf(err, "create deploy record for %s", deployInfo)
	}

	// 失败时调用方会释放锁并跳过轮询，落库后在这里刷新拓扑，展示已创建和缺失的资源
	if deployErr != nil {
		topology.NewRefresher(h.registry.DB).TriggerRefresh(ctx, topology.RefreshArgs{
			WorkspaceID:     record.WorkspaceID,
			AppID:           record.AppID,
			EnvName:         record.EnvName,
			TrafficLaneName: record.TrafficLaneName,
			ClusterID:       record.ClusterID,
			Namespace:       record.Namespace,
			ReleaseName:     record.ReleaseName,
		})

		return record.ID.Hex(), errors.Wrapf(deployErr, "deploy chart for %s", deployInfo)
	}

	return record.ID.Hex(), nil
}

// getDeployRecordForRollback 获取回滚用的部署记录。
func (h *Handler) getDeployRecordForRollback(
	ctx context.Context, appID, envName, deployID string,
) (*helmdeploy.Record, error) {
	// 查询数据库获取部署记录
	record, err := helmdeploy.GetRecord(ctx, h.registry.DB, appID, deployID)
	if err != nil {
		return nil, err
	}
	if record.EnvName != envName {
		return nil, errors.Errorf("deploy record %s does not belong to env %s", deployID, envName)
	}

	// 检查指定回滚到的版本必须是成功部署的
	if record.Status != helm.StatusDeployed {
		return nil, errors.New("target revision for rollback not in deployed status")
	}
	return record, nil
}

// execHelmAppRollbackSteps 执行 Helm 应用回滚相关步骤，返回新的部署记录 ID。
func (h *Handler) execHelmAppRollbackSteps(ctx context.Context, record *helmdeploy.Record) (string, error) {
	deployInfo := genDeployInfo(record.WorkspaceID, record.AppID, record.EnvName, record.TrafficLaneName)
	// 1. 部署前检查
	if err := deploypkg.NewPreDeployChecker(h.registry.DB, h.newSnapshotService()).
		Do(ctx, &deploypkg.PreDeployCheckParams{
			WorkspaceID:     record.WorkspaceID,
			EnvName:         record.EnvName,
			TrafficLaneName: record.TrafficLaneName,
			AppType:         bkmsapp.AppTypeHelm,
			AppID:           record.AppID,
			ImageTag:        record.ImageTag,
		}); err != nil {
		return "", errors.Wrapf(err, "pre deploy check %s", deployInfo)
	}

	// 2. 根据部署记录回滚（用旧配置创建新的一次部署）
	release, err := helmdeploy.RollbackHelmRelease(ctx, record)
	if err != nil {
		return "", errors.Wrapf(err, "rollback deploy for %s", deployInfo)
	}

	// 3. 记录新的部署记录
	timeNow := time.Now()
	newRecord := helmdeploy.Record{
		WorkspaceID:     record.WorkspaceID,
		AppID:           record.AppID,
		EnvName:         record.EnvName,
		TrafficLaneName: record.TrafficLaneName,
		Revision:        release.Revision,
		ProjectCode:     release.ProjectCode,
		ClusterID:       release.ClusterID,
		Namespace:       release.Namespace,
		ReleaseName:     release.Name,
		ChartName:       record.ChartName,
		ChartVersion:    record.ChartVersion,
		ImageTag:        record.ImageTag,
		Status:          helm.StatusUnknown,
		Operator:        auth.MustGetUser(ctx).ID,
		StartedAt:       timeNow,
		CreatedAt:       timeNow,
		UpdatedAt:       timeNow,
	}
	if err := h.helmRecords().Create(ctx, &newRecord); err != nil {
		return "", errors.Wrapf(err, "create deploy record for %s", deployInfo)
	}

	return newRecord.ID.Hex(), nil
}
