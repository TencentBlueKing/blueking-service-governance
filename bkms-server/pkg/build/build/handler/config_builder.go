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
	tagCfg, err := input.TagConfig.ToModel()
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
