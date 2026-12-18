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
	"fmt"
	"os"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"
	"github.com/spf13/cast"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/constant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rolloutstrategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/apptype"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/imagex"
)

const (
	// fullUpdateMode 全量更新
	fullUpdateMode updateMode = "Full"

	// configUpdateMode 配置更新
	configUpdateMode updateMode = "Config"

	// imageUpdateMode 镜像更新
	imageUpdateMode updateMode = "Image"

	// grayscaleUpdateMode 灰度更新
	grayscaleUpdateMode updateMode = "Grayscale"
)

const (
	// inplaceUpdateStrategy 原地更新
	inplaceUpdateStrategy strategy = "InplaceUpdate"

	// rollingUpdateStrategy 滚动更新
	rollingUpdateStrategy strategy = "RollingUpdate"
)

// errNotDeployed 环境未部署（无部署记录或已卸载），更新时跳过
var errNotDeployed = errors.New("app is not deployed in env")

// UpdateDeploy 更新部署，支持多环境（逗号分隔名称）或按环境类型批量部署
func UpdateDeploy(
	ctx context.Context,
	workspaceID, appID, envName, envType, updateSpecFilePath string,
) error {
	cli := client.New()

	// 解析并校验部署目标环境：envName 与 envType 二选一
	envNames, err := ResolveAndValidateEnvNames(ctx, cli, appID, envName, envType)
	if err != nil {
		return err
	}

	// 获取应用信息（只需一次）
	app, err := cli.GetAppMinimal(ctx, workspaceID, appID)
	if err != nil {
		return err
	}

	// 检查文件是否存在
	if _, err = os.Stat(updateSpecFilePath); err != nil {
		return errors.Wrapf(err, "update spec file %s not found", updateSpecFilePath)
	}

	fileContent, err := os.ReadFile(updateSpecFilePath)
	if err != nil {
		return errors.Wrapf(err, "read update spec file %s", updateSpecFilePath)
	}

	switch {
	case app.Type == constant.AppTypeHelm:
		return errors.New("helm app type is not supported yet")

	case apptype.IsAppModel(app.Type):
		spec := new(bkmsAppUpdateSpec)
		if err = yaml.Unmarshal(fileContent, spec); err != nil {
			return errors.Wrapf(err, "parse update spec file %s", updateSpecFilePath)
		}
		if err = spec.Validate(); err != nil {
			return err
		}
		// rollout 仅支持单个环境，必须在提交前完成校验
		if spec.isRollout() {
			if err = validateRolloutEnv(envName, envType, envNames); err != nil {
				return err
			}
		}
		spec.workspaceID = workspaceID

		// 对每个环境依次执行更新，未部署的环境跳过
		var errs []string
		for _, env := range envNames {
			updateErr := spec.handler(ctx, cli, appID, env)
			switch {
			case errors.Is(updateErr, errNotDeployed):
				fmt.Printf("- Deploy update skipped for env: %s (not deployed)\n", env)
			case updateErr != nil:
				errs = append(errs, fmt.Sprintf("env %s: %v", env, updateErr))
				fmt.Printf("✗ Deploy update failed for env: %s (%v)\n", env, updateErr)
			default:
				if spec.isRollout() {
					console.Info("✓ Rollout submitted for env: %s", env)
					console.Tips(
						"Next: bkms-cli app rollout status --app %s --env %s", appID, env,
					)
				} else {
					fmt.Printf("✓ Deploy updated successfully for env: %s\n", env)
				}
			}
		}

		if len(errs) > 0 {
			return clierr.Reportedf("deploy update failed for some envs:\n  %s", strings.Join(errs, "\n  "))
		}
		return nil

	default:
		return errors.Errorf("unknown app type: %s", app.Type)
	}
}

// Validate 验证
func (s *bkmsAppUpdateSpec) Validate() error {
	if err := validator.New().Struct(s); err != nil {
		return err
	}
	if s.Rollout != nil {
		s.Rollout.Strategy = strings.TrimSpace(s.Rollout.Strategy)
	}

	switch s.UpdateMode {
	case fullUpdateMode:
		if err := s.imageValidate(); err != nil {
			return err
		}
		if s.Rollout != nil {
			return s.rolloutFieldsValidate()
		}
		return nil

	case configUpdateMode:
		if s.Rollout != nil {
			return s.rolloutFieldsValidate()
		}
		return nil

	case imageUpdateMode:
		if s.Rollout != nil {
			return clierr.Usagef("rollout is only supported with updateMode Full or Config")
		}
		if err := s.imageValidate(); err != nil {
			return err
		}
		return s.Strategy.Validate()

	case grayscaleUpdateMode:
		if s.Rollout != nil {
			return clierr.Usagef("rollout is only supported with updateMode Full or Config")
		}
		if err := s.podsValidate(); err != nil {
			return err
		}
		return s.imageValidate()

	default:
		return errors.Errorf("unknown update strategy: %s", s.UpdateMode)
	}
}

// Validate 更新策略
func (s strategy) Validate() error {
	switch s {
	case inplaceUpdateStrategy, rollingUpdateStrategy:
		return nil
	default:
		return errors.Errorf("invalid update strategy: %s", s)
	}
}

// handler 处理四种更新模式
// 1. 全量更新，走发布接口重新发布一次，参数：imageTag、replicas；对应页面的配置+镜像更新功能（全量更新）
// 2. 配置更新，走发布接口重新发布一次，参数：config；对应页面的仅配置更新功能（全量更新）
// 3. 镜像更新，走实例更新接口，参数：imageTag、strategy；对应页面的仅镜像更新功能（全量更新）
// 4. 灰度更新，走实例更新接口，参数：imageTag、instanceIDs(pod名称)；对应页面的灰度更新功能（灰度更新）
// Full/Config 额外带 rollout 块时走分批发布：Full 为镜像+配置，Config 为仅配置（复用当前镜像）。
func (s *bkmsAppUpdateSpec) handler(ctx context.Context, cli client.Client, appID, envName string) error {
	records, err := cli.ListBKMSAppDeployRecords(ctx, appID, envName, "", "")
	if err != nil {
		return err
	}
	// 从未部署或已卸载的环境不做更新；分批发布必须基于已有部署，返回真实错误而非跳过
	if len(records) == 0 || records[0].Status == constant.DeployStatusUninstalled {
		if s.isRollout() {
			return errors.Errorf(
				"rollout requires an existing deployment in env %s: deploy the app first", envName,
			)
		}
		return errNotDeployed
	}
	latest := records[0]

	// 历史部署记录可能保存完整镜像地址，普通和分批的仅配置更新都只提交 Tag
	if s.UpdateMode == configUpdateMode {
		latest.ImageTag = imagex.Tag(latest.ImageTag)
		if latest.ImageTag == "" {
			return errors.Errorf("current deployment in env %s has no image tag: deploy the app first", envName)
		}
	}

	// rollout 指定时走分批发布：Full=镜像+配置，Config=仅配置；复用当前实例数。
	if s.isRollout() {
		return s.rollout(ctx, cli, appID, envName, latest)
	}

	switch s.UpdateMode {
	case fullUpdateMode:
		opts := client.BKMSAppDeployOptions{
			ImageTag: s.ImageTag,
			Replicas: cast.ToUint64(latest.Replicas),
		}
		return cli.CreateBKMSAppDeploy(ctx, appID, envName, opts)

	case configUpdateMode:
		opts := client.BKMSAppDeployOptions{
			ImageTag:   latest.ImageTag,
			Replicas:   cast.ToUint64(latest.Replicas),
			ConfigOnly: true,
		}
		return cli.CreateBKMSAppDeploy(ctx, appID, envName, opts)

	case imageUpdateMode:
		return cli.BatchUpdateInstance(ctx, appID, envName, s.ImageTag, string(s.Strategy))

	case grayscaleUpdateMode:
		return cli.GrayscaleUpdateInstance(ctx, appID, envName, s.ImageTag, s.podNames,
			string(inplaceUpdateStrategy))

	default:
		return errors.Errorf("unknown update mode: %s", s.UpdateMode)
	}
}

// rollout 提交分批发布：实例数量沿用当前部署记录，rollout 策略由 CLI 解析 rollout.strategy 后提交。
func (s *bkmsAppUpdateSpec) rollout(
	ctx context.Context, cli client.Client, appID, envName string, latest client.BKMSAppDeployRecord,
) error {
	if latest.Replicas <= 0 {
		return errors.Errorf(
			"current deployment in env %s has no instances (replicas=%d): "+
				"rollout requires an existing instance count",
			envName, latest.Replicas,
		)
	}

	// imageTag 由更新模式决定：
	//   Full（镜像+配置）：使用 spec 中指定的新镜像；
	//   Config（仅配置）：忽略 spec.imageTag，复用当前部署记录的镜像 Tag。
	var imageTag string
	switch s.UpdateMode {
	case fullUpdateMode:
		imageTag = s.ImageTag
		if imageTag == "" {
			return errors.Errorf("imageTag is required for rollout with updateMode Full")
		}
	case configUpdateMode:
		imageTag = latest.ImageTag
	default:
		return errors.Errorf(
			"rollout requires updateMode Full or Config with rollout.strategy, got %s", s.UpdateMode,
		)
	}

	rolloutStrategy, err := rolloutstrategy.Resolve(ctx, cli, s.workspaceID, s.Rollout.Strategy)
	if err != nil {
		return err
	}

	return cli.CreateBKMSAppDeploy(ctx, appID, envName, client.BKMSAppDeployOptions{
		ImageTag:          imageTag,
		Replicas:          cast.ToUint64(latest.Replicas),
		RolloutStrategyID: rolloutStrategy.ID,
		TrafficLaneName:   "",
		ConfigOnly:        s.UpdateMode == configUpdateMode,
	})
}

// isRollout 是否在 Full/Config 上启用了分批发布（配置了 rollout）。
func (s *bkmsAppUpdateSpec) isRollout() bool {
	return s.Rollout != nil &&
		(s.UpdateMode == fullUpdateMode || s.UpdateMode == configUpdateMode)
}

// imageValidate 镜像验证
// config更新模式不需要提交镜像tag，因此只能手动验证非空
func (s *bkmsAppUpdateSpec) imageValidate() error {
	return imageValidate(&s.ImageTag)
}

// podsValidate pod验证
// 兼容处理 写作一行使用分号的模式、以及数组的模式
func (s *bkmsAppUpdateSpec) podsValidate() error {
	pods, err := parsePodNames(s.InstanceIDs)
	if err != nil {
		return err
	}
	s.podNames = pods
	return nil
}

// rolloutFieldsValidate 校验 Full/Config 启用分批发布时不允许同时出现的字段。
// 分批发布不能修改实例数量（沿用当前部署），策略由 CLI 根据 rollout.strategy 解析。
func (s *bkmsAppUpdateSpec) rolloutFieldsValidate() error {
	if s.Rollout == nil {
		return nil
	}
	if s.Rollout.Strategy == "" {
		return clierr.Usagef("rollout.strategy is required (rollout strategy ID or name)")
	}
	if s.Replicas != nil {
		return clierr.Usagef(
			"replicas is not supported for rollout: the instance count is inherited from the " +
				"current deployment and cannot be changed; remove the replicas field",
		)
	}
	if s.Strategy != "" {
		return clierr.Usagef(
			"strategy is not supported for rollout: the rollout strategy is resolved from rollout.strategy",
		)
	}
	if s.InstanceIDs != nil {
		return clierr.Usagef(
			"instanceIDs is not supported for rollout: batch progression is driven by the rollout strategy",
		)
	}

	return nil
}

// imageValidate 镜像验证（包级函数，供多个 spec 复用）
func imageValidate(imageTag *string) error {
	*imageTag = strings.TrimSpace(*imageTag)
	if *imageTag == "" {
		return errors.Errorf("imageTag is empty")
	}
	return nil
}

// parsePodNames 解析实例名称（包级函数，供多个 spec 复用）
// 兼容处理 写作一行使用分号的模式、以及数组的模式
func parsePodNames(instanceIDs any) ([]string, error) {
	if instanceIDs == nil {
		return nil, errors.Errorf("instance id is empty")
	}
	var rawPods []string
	switch v := instanceIDs.(type) {
	case string:
		rawPods = strings.Split(v, ";")
	case []any:
		rawPods = cast.ToStringSlice(v)
	default:
		return nil, errors.Errorf("invalid instance ids: %T", instanceIDs)
	}

	pods := make([]string, 0, len(rawPods))
	for _, pod := range rawPods {
		if tmp := strings.TrimSpace(pod); tmp != "" {
			pods = append(pods, tmp)
		}
	}
	if len(pods) == 0 {
		return nil, errors.Errorf("instance ids is empty")
	}
	return pods, nil
}

// validateRolloutEnv rollout 仅支持单个环境，且不支持按环境类型展开。
func validateRolloutEnv(envName, envType string, envNames []string) error {
	if envType != "" {
		return clierr.Usagef(
			"rollout supports a single environment only: --env-type is not supported, " +
				"use --env with one environment name",
		)
	}
	if strings.Contains(envName, ",") || len(envNames) > 1 {
		return clierr.Usagef(
			"rollout supports a single environment only: specify exactly one environment name with --env",
		)
	}

	return nil
}
