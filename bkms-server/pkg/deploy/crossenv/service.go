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

package crossenv

import (
	"context"
	"runtime/debug"
	"strings"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/sync/errgroup"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	appmodeldeploysvc "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel/service"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/taskqtask/appmodeldeploypoll"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// maxConcurrency 单次请求同时下发的环境数上限
const maxConcurrency = 5

// Deployer 下发单个环境的部署，由 appmodeldeploysvc.Service 实现
type Deployer interface {
	Deploy(ctx context.Context, app *bkmsapp.Application, params appmodeldeploysvc.DeployParams) (string, error)
	UpdateAllInstances(
		ctx context.Context, app *bkmsapp.Application, params appmodeldeploysvc.InstancesUpdateParams,
	) (string, error)
}

// Target 一个目标环境
type Target struct {
	EnvName string
	// Replicas 副本数，为 nil 时保持当前副本数；仅镜像时忽略
	Replicas *int32
}

// Result 一个目标环境的下发结果
type Result struct {
	EnvName string
	// DeployID 下发成功时的部署记录 ID
	DeployID string
	// ImageTag 下发使用的镜像 Tag，仅配置时为该环境沿用的 Tag；尚未确定时为空
	ImageTag string
	// Err 校验或下发失败的原因，成功时为 nil
	Err error
}

// Service 跨环境部署编排：逐环境校验、并发下发、按请求顺序汇总结果。
// 只部署主泳道，特性环境与普通环境一样处理
type Service struct {
	db       *mongo.Database
	deployer Deployer
}

// NewService 创建跨环境部署编排服务
func NewService(db *mongo.Database, deployer Deployer) *Service {
	return &Service{db: db, deployer: deployer}
}

// Deploy 按 mode 向各目标环境下发部署，返回与 targets 顺序一致的结果；单个环境失败只记入该环境的结果。
// 调用方需已校验应用的编辑权限，环境的部署权限在这里逐个校验。
// 各环境不随请求取消而中断，避免客户端断开后只下发了部分环境。
func (s *Service) Deploy(
	ctx context.Context,
	app *bkmsapp.Application,
	mode UpdateMode,
	imageTag string,
	targets []Target,
) []Result {
	ctx = context.WithoutCancel(ctx)
	results := make([]Result, len(targets))
	var g errgroup.Group
	g.SetLimit(maxConcurrency)
	for i, target := range targets {
		g.Go(func() error {
			results[i] = s.deployEnv(ctx, app, mode, imageTag, target)
			return nil
		})
	}
	_ = g.Wait()
	return results
}

// deployEnv 校验并下发单个环境，panic 记为该环境失败，不影响其他环境
func (s *Service) deployEnv(
	ctx context.Context,
	app *bkmsapp.Application,
	mode UpdateMode,
	imageTag string,
	target Target,
) (result Result) {
	result.EnvName = target.EnvName
	defer func() {
		if r := recover(); r != nil {
			log.Errorf(
				ctx, "cross env deploy app %s to env %s panic: %v\n%s", app.ID, target.EnvName, r, debug.Stack(),
			)
			result.DeployID = ""
			result.Err = errors.Errorf("deploy app %s to env %s panic: %v", app.ID, target.EnvName, r)
		}
	}()

	env, configTag, err := s.checkEnv(ctx, app, mode, target.EnvName)
	if err != nil {
		result.Err = err
		return result
	}

	var deployID string
	switch mode {
	case UpdateModeImage:
		// 仅镜像即原地重启
		result.ImageTag = imageTag
		deployID, err = s.restartInPlace(ctx, app, env, imageTag)
	case UpdateModeConfig:
		result.ImageTag = configTag
		deployID, err = s.redeploy(ctx, app, env, configTag, target.Replicas)
	default:
		result.ImageTag = imageTag
		deployID, err = s.redeploy(ctx, app, env, imageTag, target.Replicas)
	}
	if err != nil {
		result.Err = err
		return result
	}
	if err = appmodeldeploypoll.Enqueue(ctx, s.db, app, env.Name, "", deployID); err != nil {
		result.Err = errors.Wrapf(err, "env %s", env.Name)
		return result
	}
	result.DeployID = deployID
	return result
}

// CheckResult 一个环境的预检查结果
type CheckResult struct {
	EnvName string
	// ImageTag 仅配置且可部署时为该环境沿用的镜像 Tag，其余为空
	ImageTag string
	// Err 不能按该更新方式部署的原因，可部署时为 nil
	Err error
}

// Check 按 mode 逐环境执行与 Deploy 下发前相同的校验，返回与 envNames 顺序一致的结果；只读，不下发、不写记录。
// 调用方需已校验应用的编辑权限，环境的部署权限在这里逐个校验
func (s *Service) Check(
	ctx context.Context,
	app *bkmsapp.Application,
	mode UpdateMode,
	envNames []string,
) []CheckResult {
	results := make([]CheckResult, len(envNames))
	var g errgroup.Group
	g.SetLimit(maxConcurrency)
	for i, envName := range envNames {
		g.Go(func() error {
			results[i] = s.checkEnvResult(ctx, app, mode, envName)
			return nil
		})
	}
	_ = g.Wait()
	return results
}

// checkEnvResult 预检查单个环境，panic 记为该环境失败，不影响其他环境
func (s *Service) checkEnvResult(
	ctx context.Context,
	app *bkmsapp.Application,
	mode UpdateMode,
	envName string,
) (result CheckResult) {
	result.EnvName = envName
	defer func() {
		if r := recover(); r != nil {
			log.Errorf(ctx, "cross env deploy check app %s env %s panic: %v\n%s", app.ID, envName, r, debug.Stack())
			result.ImageTag = ""
			result.Err = errors.Errorf("check app %s env %s panic: %v", app.ID, envName, r)
		}
	}()
	_, result.ImageTag, result.Err = s.checkEnv(ctx, app, mode, envName)
	return result
}

// checkEnv 校验环境可以按 mode 发起部署，预检查与下发共用。返回环境与仅配置时沿用的镜像 Tag（其余更新方式为空）：
//   - 全部更新方式：validateEnv 的公共校验
//   - 仅配置：环境已部署且未回滚，见 resolveImageTag
//   - 仅镜像：非联邦集群、已部署且主工作负载支持原地更新
func (s *Service) checkEnv(
	ctx context.Context,
	app *bkmsapp.Application,
	mode UpdateMode,
	envName string,
) (*envmodel.Environment, string, error) {
	env, latest, err := s.validateEnv(ctx, app, envName)
	if err != nil {
		return nil, "", err
	}
	switch mode {
	case UpdateModeConfig:
		var tag string
		if tag, err = resolveImageTag(latest); err != nil {
			return nil, "", errors.Wrapf(err, "env %s", envName)
		}
		return env, tag, nil
	case UpdateModeImage:
		if err = checkInplaceRestartable(env, latest); err != nil {
			return nil, "", errors.Wrapf(err, "env %s", envName)
		}
	}
	return env, "", nil
}

// redeploy 以指定镜像 Tag 重新部署环境，返回部署 ID
func (s *Service) redeploy(
	ctx context.Context,
	app *bkmsapp.Application,
	env *envmodel.Environment,
	imageTag string,
	replicas *int32,
) (string, error) {
	deployID, err := s.deployer.Deploy(ctx, app, appmodeldeploysvc.DeployParams{
		EnvName:      env.Name,
		ImageTag:     imageTag,
		Replicas:     replicas,
		DeploySource: appmodeldeploy.DeploySourceCrossEnvDeploy,
	})
	if err != nil {
		return "", &DeployError{Env: env, Err: err}
	}
	return deployID, nil
}

// restartInPlace 原地重启：以原地更新的方式更新环境全部实例的镜像，副本数保持不变。
// 调用前需已通过 checkEnv 的校验；部署服务会按下发时的最新记录再校验，并做部署前检查（含镜像晋级）
func (s *Service) restartInPlace(
	ctx context.Context,
	app *bkmsapp.Application,
	env *envmodel.Environment,
	imageTag string,
) (string, error) {
	deployID, err := s.deployer.UpdateAllInstances(ctx, app, appmodeldeploysvc.InstancesUpdateParams{
		EnvName:        env.Name,
		ImageTag:       imageTag,
		UpdateStrategy: string(tkex.InPlaceGameDeploymentUpdateStrategyType),
		DeploySource:   appmodeldeploy.DeploySourceCrossEnvDeploy,
	})
	if err != nil {
		return "", errors.Wrapf(err, "env %s", env.Name)
	}
	return deployID, nil
}

// validateEnv 校验环境可以发起部署，返回环境与主泳道的最新部署记录（没有记录时为 nil）。
// 依次校验：环境存在、部署权限、应用可见环境、没有正在进行的卸载与分批发布
func (s *Service) validateEnv(
	ctx context.Context,
	app *bkmsapp.Application,
	envName string,
) (*envmodel.Environment, *appmodeldeploy.Record, error) {
	env, err := store.Of(s.db, envmodel.EnvMeta).Get(ctx, envmodel.AppEnvByName(app.WorkspaceID, app.ID, envName))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "get workspace %s env %s", app.WorkspaceID, envName)
	}
	// 校验权限，多环境部署时，如果某个环境无权限不会影响其他环境部署，单这个环境报错
	if err = perm.NewManager().HasDeployEnvPerm(ctx, app.WorkspaceID, envName); err != nil {
		return nil, nil, errors.Wrapf(ErrNoDeployEnvPerm, "env %s: %v", envName, err)
	}
	if err = app.CheckVisibleEnv(env); err != nil {
		return nil, nil, err
	}

	latest, err := appmodeldeploy.GetLatestRecord(ctx, s.db, app.ID, envName, "")
	if errors.Is(err, appmodeldeploy.ErrDeployRecordNotFound) {
		return env, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if latest.Status == appmodeldeploy.StatusUninstalling {
		return nil, nil, errors.Wrapf(ErrEnvUninstalling, "env %s deploy record %s", envName, latest.ID.Hex())
	}
	if latest.IsBatchReleasing() {
		return nil, nil, errors.Wrapf(
			batchrelease.ErrBatchReleaseInProgress, "env %s deploy record %s", envName, latest.ID.Hex(),
		)
	}
	return env, latest, nil
}

// resolveImageTag 确定仅配置重新部署沿用的镜像 Tag，即最新部署记录的 Tag。
// 要求环境已部署：最新记录失败、轮询超时等允许重新下发，没有记录或已卸载时拒绝。
// 分批发布回滚后实例运行的是旧版本，记录的镜像仍是回滚掉的新版本，且无法可靠确定回滚到的版本，因此拒绝
func resolveImageTag(latest *appmodeldeploy.Record) (string, error) {
	if latest == nil || latest.Status.IsUninstall() {
		return "", appmodeldeploy.ErrEnvNotDeployed
	}
	if latest.Status == appmodeldeploy.StatusRolledBack {
		return "", errors.Wrapf(ErrEnvRolledBack, "deploy record %s", latest.ID.Hex())
	}
	return tagOf(latest.ImageTag), nil
}

// checkInplaceRestartable 校验环境能否原地重启：联邦集群不支持，环境需已部署且主工作负载支持原地更新
func checkInplaceRestartable(env *envmodel.Environment, latest *appmodeldeploy.Record) error {
	if env.Cluster.IsFederation {
		return errors.Wrapf(ErrInplaceNotSupportedOnFederation, "cluster %s", env.Cluster.ClusterID)
	}
	if latest == nil {
		return errors.Wrap(appmodeldeploy.ErrEnvNotDeployed, "no deploy record")
	}
	return appmodeldeploy.CheckInplaceUpdatable(latest)
}

// tagOf 取镜像引用中的 Tag，与单环境部署页面回填当前 Tag 的规则一致
func tagOf(image string) string {
	return image[strings.LastIndex(image, ":")+1:]
}
