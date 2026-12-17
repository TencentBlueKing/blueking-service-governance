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

// buildConfigFromInput 整包更新入参 → AppBuildConfig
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
	// 作用于当前默认配置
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

// appBuildConfigFromContent 来源 + 配置内容 → AppBuildConfig（ID/名称由调用方填）。
// 调用方须已确认来源为代码仓库（如 validateAppForConfigWrite）。
func appBuildConfigFromContent(
	src *imagebuild.BuildSource, content buildserializer.BuildConfigContentInput,
) (*imagebuild.AppBuildConfig, error) {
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

// tagConfigFromInput 转换 Tag 配置；自定义选项须能拼出可用 Tag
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
