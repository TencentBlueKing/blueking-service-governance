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
	"context"

	"github.com/pkg/errors"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/secret"
	k8sworkload "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload/defaults"
)

// DeployImage 主容器镜像和拉取凭证使用同一份构建配置
type DeployImage struct {
	config *build.AppBuildConfig
	repo   string
	tag    string
	// pullCfgHash 用于实例更新时判断镜像拉取配置是否变化
	pullCfgHash string
	configOnly  bool
}

func (i DeployImage) buildReference() string {
	return i.repo + ":" + i.tag
}

// matchesWorkload 仅配置更新必须比对目标环境的完整镜像，不能只比较同名 Tag
func (i DeployImage) matchesWorkload(live *k8sworkload.View) bool {
	for _, container := range live.Containers {
		if container.Name == defaults.WorkloadMainContainerName {
			return container.Image == i.buildReference()
		}
	}
	return false
}

func (i DeployImage) canUpdateInstances(record *Record) bool {
	if record.ImagePullCfgHash != "" {
		return record.ImagePullCfgHash == i.pullCfgHash
	}

	// 旧记录没有拉取配置哈希，应用级私有仓库需先完整部署一次；其他来源仍由 Patch 校验实际仓库
	return i.config.Image == nil || i.config.Image.Username == ""
}

// ResolveImage 按应用构建配置解析目标镜像，自动部署还需核对构建记录中的产物
func (d *Deployer) ResolveImage(
	ctx context.Context, tag string, configOnly bool, buildInfo *BuildAutoDeployInfo,
) (DeployImage, error) {
	cfg, err := build.GetAppBuildConfig(ctx, d.db, d.app.ID)
	if err != nil {
		return DeployImage{}, errors.Wrapf(err, "get build config for app %s", d.app.ID)
	}

	info, err := build.ResolveImageRepoInfo(ctx, d.db, cfg, d.app.WorkspaceID, d.app.Name)
	if err != nil {
		return DeployImage{}, errors.Wrapf(err, "prepare image %s for app %s", tag, d.app.ID)
	}

	image := DeployImage{
		config:      cfg,
		repo:        info.RepoName,
		tag:         tag,
		pullCfgHash: secret.GeneratePullCfgHash(info.RepoName, info.Username, info.Password),
		configOnly:  configOnly,
	}

	// 构建期间允许编辑来源，但自动部署只能使用该构建记录对应的产物
	if buildInfo != nil && buildInfo.Artifact != image.buildReference() {
		return DeployImage{}, errors.Errorf(
			"image repository changed during build for app %s; automatic deployment stopped", d.app.ID,
		)
	}

	return image, nil
}

// checkCurrentImage 仅更新配置时要求目标泳道已部署，且主容器镜像与本次目标一致
func (d *Deployer) checkCurrentImage(
	ctx context.Context, image DeployImage, env *bkmsenv.Environment, trafficLaneName string,
) error {
	if !image.configOnly {
		return nil
	}

	live, err := d.getLiveWorkload(ctx, env, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "get live workload")
	}

	if live == nil {
		return ErrEnvNotDeployed
	}

	if !image.matchesWorkload(live) {
		return ErrCurrentImageChanged
	}

	return nil
}
