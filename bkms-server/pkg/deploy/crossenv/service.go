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
}

// Target 一个目标环境
type Target struct {
	EnvName string
	// Replicas 副本数，为 nil 时保持当前副本数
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
//
// 涉及的模型：environments、app_model_deploy_records，以及部署服务涉及的模型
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

	env, latest, err := s.validateEnv(ctx, app, target.EnvName)
	if err != nil {
		result.Err = err
		return result
	}
	result.ImageTag, err = resolveImageTag(mode, imageTag, latest)
	if err != nil {
		result.Err = errors.Wrapf(err, "env %s", target.EnvName)
		return result
	}

	deployID, err := s.deployer.Deploy(ctx, app, appmodeldeploysvc.DeployParams{
		EnvName:      env.Name,
		ImageTag:     result.ImageTag,
		Replicas:     target.Replicas,
		DeploySource: appmodeldeploy.DeploySourceCrossEnvDeploy,
	})
	if err != nil {
		result.Err = &DeployError{Env: env, Err: err}
		return result
	}
	if err = appmodeldeploypoll.Enqueue(ctx, s.db, app, env.Name, "", deployID); err != nil {
		result.Err = errors.Wrapf(err, "env %s", env.Name)
		return result
	}
	result.DeployID = deployID
	return result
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

// resolveImageTag 按更新方式确定下发的镜像 Tag：镜像+配置使用请求指定的 Tag，仅配置沿用最新部署记录的 Tag。
// 仅配置要求环境已部署：最新记录失败、轮询超时等允许重新下发，没有记录或已卸载时拒绝。
// 分批发布回滚后实例运行的是旧版本，记录的镜像仍是回滚掉的新版本，且无法可靠确定回滚到的版本，因此拒绝
func resolveImageTag(mode UpdateMode, imageTag string, latest *appmodeldeploy.Record) (string, error) {
	switch mode {
	case UpdateModeBoth:
		return imageTag, nil
	case UpdateModeConfig:
		if latest == nil || latest.Status.IsUninstall() {
			return "", appmodeldeploy.ErrEnvNotDeployed
		}
		if latest.Status == appmodeldeploy.StatusRolledBack {
			return "", errors.Wrapf(ErrEnvRolledBack, "deploy record %s", latest.ID.Hex())
		}
		return tagOf(latest.ImageTag), nil
	default:
		// TODO: 接入仅镜像（原地重启）
		return "", errors.Wrapf(ErrUpdateModeNotImplemented, "update mode %s", mode)
	}
}

// tagOf 取镜像引用中的 Tag，与单环境部署页面回填当前 Tag 的规则一致
func tagOf(image string) string {
	return image[strings.LastIndex(image, ":")+1:]
}
