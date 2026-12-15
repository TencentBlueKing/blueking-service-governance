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

package serializer

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
)

// BuildConfigURIInput is the path input for APIs scoped by one build config.
type BuildConfigURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,max=63,uri_slug"`
	// 构建配置 ID
	ConfigID string `uri:"configID" binding:"required,mongodb"`
}

// ObjectID returns the build config ID; ConfigID has been validated by binding.
func (i *BuildConfigURIInput) ObjectID() bson.ObjectID {
	id, _ := bson.ObjectIDFromHex(i.ConfigID)
	return id
}

// BuildConfigContentInput is the JSON representation of the content of one code repository build config.
type BuildConfigContentInput struct {
	// 镜像 Tag 配置
	TagConfig *TagConfigInput `json:"tagConfig,omitempty"`
	// 构建选项
	CodeRepo *RepositoryBuildOptionsInput `json:"codeRepo,omitempty"`
}

// SaveBuildConfigInput is the JSON body for creating or updating one build config.
type SaveBuildConfigInput struct {
	// 配置名称，同一应用下不重复，最长 32 个字符
	Name string `json:"name" binding:"required,max=32"`
	BuildConfigContentInput
}

// CloneBuildConfigInput is the JSON body for cloning one build config.
type CloneBuildConfigInput struct {
	// 新配置的名称，同一应用下不重复，最长 32 个字符
	Name string `json:"name" binding:"required,max=32"`
}

// UpdateBuildSourceInput is the JSON body for updating the code repository of an application.
type UpdateBuildSourceInput struct {
	// 代码库
	CodeRepo *CodeRepoInput `json:"codeRepo" binding:"required"`
}

// CodeRepoOutputObj is the JSON representation of the code repository of a build source.
type CodeRepoOutputObj struct {
	// 代码源名称
	Type string `json:"type"`
	// 蓝盾侧仓库别名
	RepoAlias string `json:"repoAlias"`
	// 代码仓库地址
	RepoURL string `json:"repoURL"`
}

// PipelineOutputObj is the JSON representation of the pipeline of a build source.
type PipelineOutputObj struct {
	// 蓝盾流水线 ID
	PipelineID string `json:"pipelineID"`
}

// BuildSourceOutputObj is the JSON representation of the build source of an application.
type BuildSourceOutputObj struct {
	// 应用 ID
	AppID string `json:"appID"`
	// 构建来源
	SourceType string `json:"sourceType"`
	// 代码库，仅代码仓库来源返回
	CodeRepo *CodeRepoOutputObj `json:"codeRepo,omitempty"`
	// 流水线，仅流水线来源返回
	Pipeline *PipelineOutputObj `json:"pipeline,omitempty"`
	// 默认构建配置 ID
	DefaultConfigID string `json:"defaultConfigID"`
	// 更新时间
	UpdatedAt time.Time `json:"updatedAt"`
}

// FromModel fills output fields from a build source model.
func (o *BuildSourceOutputObj) FromModel(src *imagebuild.BuildSource) *BuildSourceOutputObj {
	if src == nil {
		return nil
	}
	*o = BuildSourceOutputObj{
		AppID:      src.AppID,
		SourceType: string(src.SourceType),
		UpdatedAt:  src.UpdatedAt,
	}
	if src.CodeRepo != nil {
		o.CodeRepo = &CodeRepoOutputObj{
			Type:      string(src.CodeRepo.Type),
			RepoAlias: src.CodeRepo.RepoAlias,
			RepoURL:   src.CodeRepo.RepoURL,
		}
	}
	if src.PipelineID != "" {
		o.Pipeline = &PipelineOutputObj{PipelineID: src.PipelineID}
	}
	if src.DefaultConfigID != nil {
		o.DefaultConfigID = src.DefaultConfigID.Hex()
	}
	return o
}

// BuildSourceOutput is the JSON response for the build source of an application.
type BuildSourceOutput struct {
	// 构建来源
	Data *BuildSourceOutputObj `json:"data"`
}

// BuildConfigDetailOutputObj is the JSON representation of one build config together with the build source.
type BuildConfigDetailOutputObj struct {
	// 构建配置 ID
	ID string `json:"id"`
	// 配置名称，应用创建时生成或存量迁移而来的默认配置可能为空
	Name string `json:"name"`
	// 是否为默认配置
	IsDefault bool `json:"isDefault"`
	BuildConfigOutputObj
	// 创建人，存量迁移而来的配置为空
	Creator string `json:"creator"`
	// 最近一次修改人，存量迁移而来的配置为空
	Updater string `json:"updater"`
}

// FromModel fills output fields from a build config model.
func (o *BuildConfigDetailOutputObj) FromModel(cfg *imagebuild.AppBuildConfig) *BuildConfigDetailOutputObj {
	if cfg == nil {
		return nil
	}
	*o = BuildConfigDetailOutputObj{
		ID:        cfg.ConfigID.Hex(),
		Name:      cfg.ConfigName,
		IsDefault: cfg.IsDefault,
		Creator:   cfg.Creator,
		Updater:   cfg.Updater,
	}
	o.BuildConfigOutputObj.FromModel(cfg)
	return o
}

// BuildConfigOutput is the JSON response for one build config.
type BuildConfigOutput struct {
	// 构建配置详情
	Data *BuildConfigDetailOutputObj `json:"data"`
}

// ListBuildConfigsOutput is the JSON response for listing build configs.
type ListBuildConfigsOutput struct {
	// 构建配置列表，默认配置排在最前，其余按创建时间升序
	Data []*BuildConfigDetailOutputObj `json:"data"`
}
