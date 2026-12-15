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

package handler

import (
	"github.com/samber/lo"

	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
)

// buildConfigFromInput converts the request payload into a persisted build
// config and applies the business validation needed by downstream build flows.
func buildConfigFromInput(
	appID string,
	input buildserializer.UpdateBuildConfigInput,
	dataBefore *imagebuild.AppBuildConfig,
) (*imagebuild.AppBuildConfig, error) {
	tagCfg, err := tagConfigFromInput(input.TagConfig)
	if err != nil {
		return nil, err
	}
	cfg := &imagebuild.AppBuildConfig{
		AppID:      appID,
		SourceType: imagebuild.SourceType(input.SourceType),
		TagConfig:  tagCfg,
	}
	// 整包更新不带配置 ID，始终作用于读出 dataBefore 的默认配置
	if dataBefore != nil {
		cfg.ConfigID, cfg.ConfigName = dataBefore.ConfigID, dataBefore.ConfigName
	}

	switch cfg.SourceType {
	case imagebuild.SourceTypeImageRegistry:
		if input.Image == nil {
			return nil, bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("image configuration is required"))
		}
		cfg.Image = &imagebuild.ImageConfig{Name: input.Image.Name}
		var existingImage *imagebuild.ImageConfig
		if dataBefore != nil {
			existingImage = dataBefore.Image
		}
		if err := cfg.Image.SetUserPass(existingImage, input.Image.Username, input.Image.Password); err != nil {
			return nil, bkerrs.Wrap(
				err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid image registry credentials"),
			)
		}
	case imagebuild.SourceTypeCodeRepository:
		if input.CodeRepo == nil {
			return nil, bkerrs.New(
				bkerrs.ErrCodeInvalidArgument, i18n.Msg("code repository configuration is required"),
			)
		}
		codeRepo, err := input.CodeRepo.ToModel()
		if err != nil {
			return nil, bkerrs.Wrap(
				err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid code repository configuration"),
			)
		}
		cfg.CodeRepo = codeRepo
	case imagebuild.SourceTypePipeline:
		if input.Pipeline == nil {
			return nil, bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("pipeline configuration is required"))
		}
		cfg.Pipeline = &imagebuild.PipelineConfig{
			PipelineID: input.Pipeline.PipelineID,
			Params:     input.Pipeline.Params,
		}
	default:
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid build source type"))
	}

	return cfg, nil
}

// buildSourceFromInput 转换修改代码库的请求
func buildSourceFromInput(
	appID string, input buildserializer.UpdateBuildSourceInput,
) (*imagebuild.BuildSource, error) {
	repo, err := input.CodeRepo.ToModel()
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid code repository configuration"))
	}
	return &imagebuild.BuildSource{AppID: appID, SourceType: imagebuild.SourceTypeCodeRepository, CodeRepo: repo}, nil
}

// appBuildConfigFromContent 以代码仓库来源 src 与一份配置内容合成完整构建配置，配置 ID 与名称由调用方填写
func appBuildConfigFromContent(
	src *imagebuild.BuildSource, content buildserializer.BuildConfigContentInput,
) (*imagebuild.AppBuildConfig, error) {
	if src.SourceType != imagebuild.SourceTypeCodeRepository {
		return nil, errSourceUnsupported()
	}
	tagCfg, err := tagConfigFromInput(content.TagConfig)
	if err != nil {
		return nil, err
	}
	if content.CodeRepo == nil {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("code repository configuration is required"))
	}
	buildCfg, err := content.CodeRepo.ToModel()
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid code repository configuration"))
	}
	return &imagebuild.AppBuildConfig{
		AppID:      src.AppID,
		SourceType: src.SourceType,
		TagConfig:  tagCfg,
		CodeRepo:   &imagebuild.CodeRepoConfig{CodeRepo: lo.FromPtr(src.CodeRepo), CodeRepoBuildConfig: *buildCfg},
	}, nil
}

// errSourceUnsupported 配置管理接口只支持修改代码仓库来源；流水线、镜像仓库来源只有一份配置，使用整包更新接口修改
func errSourceUnsupported() error {
	return bkerrs.New(
		bkerrs.ErrCodeInvalidRequest, i18n.Msg("this build source does not support managing build configurations"),
	)
}

// tagConfigFromInput 转换镜像 Tag 配置。Tag 配置可选，但填写了自定义选项时必须能拼出可用的 Tag
func tagConfigFromInput(input *buildserializer.TagConfigInput) (imagebuild.TagConfig, error) {
	if input == nil {
		return imagebuild.TagConfig{}, nil
	}
	tagCfg := imagebuild.TagConfig{Type: imagebuild.VersionType(input.Type)}
	if input.Type != string(imagebuild.VersionTypeCustom) || input.CustomOpts == nil {
		return tagCfg, nil
	}
	opts := input.CustomOpts
	if len(opts.Prefix) > imagebuild.MaxCustomTagPrefixLength {
		return tagCfg, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("custom image tag prefix must be at most %d characters"),
			imagebuild.MaxCustomTagPrefixLength,
		)
	}
	if !opts.WithRevision && !opts.WithBuildTime && opts.Prefix == "" {
		return tagCfg, bkerrs.New(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("custom image tag must include a prefix, revision, or build time"),
		)
	}
	tagCfg.CustomOpts = &imagebuild.CustomTagOpts{
		Prefix:        opts.Prefix,
		WithRevision:  opts.WithRevision,
		WithBuildTime: opts.WithBuildTime,
	}
	return tagCfg, nil
}
