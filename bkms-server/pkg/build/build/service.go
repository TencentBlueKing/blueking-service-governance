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

// Package build 提供应用构建业务逻辑编排。
package build

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cast"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelinevar"
	imgbuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/platformbuild"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
)

// ErrWorkspaceImageCredentialMissing 本次会拉取自定义镜像，但工作空间生效镜像源没有蓝盾凭证
var ErrWorkspaceImageCredentialMissing = errors.New(
	"workspace image registry credential is not configured",
)

// BuildResult 构建执行结果
type BuildResult struct {
	PipelineType    string
	BuildConfigName string
	Record          *imgbuild.Record
}

// Service 负责构建相关业务编排
type Service struct {
	db                      *mongo.Database
	imageReferenceValidator ImageReferenceValidator
	customImageChecker      CustomImageChecker
}

// NewService 创建构建服务。
// 依赖参数按"先依赖后数据"顺序传入，且所有依赖均为必选：任何一个为 nil 都会直接返回错误，
// 避免运行时才发现依赖缺失。
func NewService(
	db *mongo.Database,
	imageReferenceValidator ImageReferenceValidator,
	customImageChecker CustomImageChecker,
) (*Service, error) {
	if db == nil {
		return nil, errors.New("build service dependencies not initialized")
	}
	if imageReferenceValidator == nil {
		return nil, errors.New("imageReferenceValidator must not be nil")
	}
	if customImageChecker == nil {
		return nil, errors.New("customImageChecker must not be nil")
	}
	return &Service{
		db:                      db,
		imageReferenceValidator: imageReferenceValidator,
		customImageChecker:      customImageChecker,
	}, nil
}

// validateBeforeBuild 校验构建触发前置条件
func (s *Service) validateBeforeBuild(
	ctx context.Context, app *bkmsapp.Application, cfg *imgbuild.AppBuildConfig,
) error {
	if cfg == nil || cfg.SourceType != imgbuild.SourceTypeCodeRepository || cfg.CodeRepo == nil {
		return nil
	}
	if cfg.CodeRepo.EffectiveImageBuildMode() != imgbuild.ImageBuildModePlatform {
		return nil
	}
	if config.G.ImageBuild.ToolchainBaseURL == "" {
		return errors.New("imageBuild.toolchainBaseURL is required for platform image build")
	}
	if app == nil {
		return errors.New("application must not be nil for platform generated Dockerfile build")
	}
	// 平台生成 Dockerfile 的支持范围由能力声明决定（trpc、blank 的 go，以及 blank 的 python）
	platformBuild := mods.Of(app).PlatformBuild
	if _, err := platformbuild.DockerfileLanguage(platformBuild); err != nil {
		return errors.Wrap(err, "platform generated Dockerfile build")
	}
	// 确保 builder & runner 镜像可用：落在工作空间生效镜像源路径下的按自定义镜像向仓库确认，
	// 其余仍要求来自平台维护的运行时镜像清单；不需要构建镜像的语言留空时跳过 builder
	if err := ValidatePlatformBuildImages(
		ctx, s.imageReferenceValidator, s.customImageChecker, platformBuild, cfg, app.WorkspaceID,
	); err != nil {
		return errors.Wrap(err, "validate platform generated Dockerfile build images")
	}
	// 自定义镜像拉取依赖蓝盾凭证，缺凭证时拦在触发侧，避免进入蓝盾后再失败
	if err := s.validateCustomImageCredential(ctx, app, cfg); err != nil {
		return errors.Wrap(err, "validate custom image credential before build")
	}
	return nil
}

// validateCustomImageCredential 本次会拉自定义镜像时，要求生效镜像源已有 bkCICredentialID
func (s *Service) validateCustomImageCredential(
	ctx context.Context, app *bkmsapp.Application, cfg *imgbuild.AppBuildConfig,
) error {
	if cfg.CodeRepo.PlatformBuildConfig == nil {
		return nil
	}
	usesCustom, err := s.usesCustomBuildImage(
		ctx, app.WorkspaceID,
		cfg.CodeRepo.PlatformBuildConfig.BuilderImage,
		cfg.CodeRepo.PlatformBuildConfig.RunnerImage,
	)
	if err != nil {
		return errors.Wrap(err, "classify custom build images")
	}
	if !usesCustom {
		return nil
	}
	registry, err := workspace.GetWorkspaceImageRegistry(ctx, s.db, app.WorkspaceID)
	if err != nil {
		return errors.Wrapf(err, "get workspace %s image registry", app.WorkspaceID)
	}
	if strings.TrimSpace(registry.BkCICredentialID) != "" {
		return nil
	}
	return errors.Wrap(
		ErrWorkspaceImageCredentialMissing,
		"complete workspace image registry setup before pulling custom images",
	)
}

// usesCustomBuildImage builder / runner 是否有一条落在工作空间生效镜像源路径下
//
// 空镜像不参与判定：单阶段模板（如 python）不配置构建镜像
func (s *Service) usesCustomBuildImage(ctx context.Context, workspaceID string, images ...string) (bool, error) {
	if s.customImageChecker == nil || workspaceID == "" {
		return false, nil
	}
	for _, image := range images {
		if image == "" {
			continue
		}

		ref, err := workloadruntime.ParseTaggedImageReference(image)
		if err != nil {
			return false, errors.Wrapf(err, "parse image %s", image)
		}
		matches, err := s.customImageChecker.MatchesWorkspaceRegistry(ctx, workspaceID, ref.Name)
		if err != nil {
			return false, errors.Wrapf(err, "classify image %s", image)
		}
		if matches {
			return true, nil
		}
	}
	return false, nil
}

// Build 执行构建并落库，返回构建结果。
// buildConfigID 为空时使用应用的默认构建配置。
func (s *Service) Build(
	ctx context.Context, app *bkmsapp.Application, rev revision.CodeRevision, imageTag, buildConfigID string,
) (*BuildResult, error) {
	parsedConfigID, err := imgbuild.ParseOptionalBuildConfigID(buildConfigID)
	if err != nil {
		return nil, errors.Wrapf(err, "parse build config id for app %s", app.ID)
	}
	cfg, err := imgbuild.GetAppBuildConfig(ctx, s.db, app.ID, imgbuild.WithConfigID(parsedConfigID))
	if err != nil {
		return nil, errors.Wrapf(err, "get app %s build config", app.ID)
	}

	// 代码仓库构建必须知道检出哪份代码；自定义流水线由用户流水线自行决定，维持允许为空
	// 放在 validateBeforeBuild 之前，避免参数错误时还去请求镜像源等外部依赖
	if cfg.SourceType == imgbuild.SourceTypeCodeRepository && rev.Value == "" {
		return nil, errors.Wrapf(revision.ErrRequired, "build app %s", app.ID)
	}

	if err = s.validateBeforeBuild(ctx, app, cfg); err != nil {
		return nil, errors.Wrapf(err, "validate app %s build before start", app.ID)
	}

	buildState, params, err := imgbuild.ExecuteBKCIPipelineBuild(ctx, s.db, app, cfg, rev, imageTag)
	if err != nil {
		return nil, errors.Wrapf(err, "execute bkci pipeline build for %s", app.ID)
	}

	timeNow := time.Now()
	startTimestamp := cast.ToInt64(buildState.Variables[pipelinevar.BuildStartTime])
	configID := cfg.ConfigID
	buildRecord := &imgbuild.Record{
		WorkspaceID:   app.WorkspaceID,
		AppID:         app.ID,
		BuildConfigID: &configID,
		PipelineID:    buildState.PipelineID,
		BuildID:       buildState.BuildID,
		Params:        params,
		Artifact: fmt.Sprintf(
			"%s/%s:%s",
			params[pipelineparam.ImageRegistry],
			params[pipelineparam.ImageName],
			params[pipelineparam.ImageTag],
		),
		Status:      imgbuild.StatusRunning,
		Operator:    auth.MustGetUser(ctx).ID,
		TriggerType: imgbuild.TriggerTypeManual,
		StartedAt:   lo.Ternary(startTimestamp != 0, time.UnixMilli(startTimestamp), timeNow),
		CreatedAt:   timeNow,
		UpdatedAt:   timeNow,
	}
	if err = imgbuild.CreateRecord(ctx, s.db, buildRecord); err != nil {
		return nil, err
	}

	return &BuildResult{
		PipelineType:    cfg.PipelineType(),
		BuildConfigName: cfg.ConfigName,
		Record:          buildRecord,
	}, nil
}
