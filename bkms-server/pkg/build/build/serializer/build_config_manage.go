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
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
)

// BuildConfigURIInput 按配置 ID 定位的路径参数
type BuildConfigURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,max=63,uri_slug"`
	// 构建配置 ID
	ConfigID string `uri:"configID" binding:"required,mongodb"`
}

// ObjectID 返回已通过 binding 校验的配置 ID
func (i *BuildConfigURIInput) ObjectID() bson.ObjectID {
	id, _ := bson.ObjectIDFromHex(i.ConfigID)
	return id
}

// BuildConfigContentInput 单份代码仓库构建配置内容
type BuildConfigContentInput struct {
	// 镜像 Tag 配置
	TagConfig *TagConfigInput `json:"tagConfig,omitempty"`
	// 构建选项
	CodeRepo *RepositoryBuildOptionsInput `json:"codeRepo,omitempty"`
}

// ToAppBuildConfig 以来源上的代码库与本内容合成 AppBuildConfig（ID/名称由调用方填）。
// 调用方须已确认来源为代码仓库。
func (c BuildConfigContentInput) ToAppBuildConfig(src *imagebuild.BuildSource) (*imagebuild.AppBuildConfig, error) {
	tagCfg, err := c.TagConfig.ToModel()
	if err != nil {
		return nil, err
	}
	if c.CodeRepo == nil {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("code repository configuration is required"))
	}
	buildCfg, err := c.CodeRepo.ToModel()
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

// SaveBuildConfigInput 创建/更新构建配置请求体
type SaveBuildConfigInput struct {
	// 配置名称（未删除间唯一，最长 32）
	Name string `json:"name" binding:"required,max=32"`
	BuildConfigContentInput
}

// CloneBuildConfigInput 克隆构建配置请求体
type CloneBuildConfigInput struct {
	// 新配置名称（未删除间唯一，最长 32）
	Name string `json:"name" binding:"required,max=32"`
}

var (
	// ErrDuplicateBranchConfigID 同一配置在分支更新列表中重复出现。
	ErrDuplicateBranchConfigID = errors.New("duplicate config ID in branch updates")
	// ErrBlankDefaultBranch 默认分支仅含空白字符。
	ErrBlankDefaultBranch = errors.New("blank default branch")
)

// BranchUpdateInput 切换代码库时指定一份配置的新默认分支
type BranchUpdateInput struct {
	ConfigID      string `json:"configID" binding:"required,mongodb"`
	DefaultBranch string `json:"defaultBranch" binding:"required,max=255"`
}

// UpdateBuildSourceInput 修改代码库请求体
type UpdateBuildSourceInput struct {
	// 代码库
	CodeRepo *CodeRepoInput `json:"codeRepo" binding:"required"`
	// 可选，按配置 ID 批量修改默认分支，未指定的配置保留原分支
	BranchUpdates []BranchUpdateInput `json:"branchUpdates,omitempty" binding:"omitempty,dive"`
}

// BranchesByConfigID 按解析后的 ID 去重，避免同一 ID 的大小写变体重复提交。
func (i UpdateBuildSourceInput) BranchesByConfigID() (map[bson.ObjectID]string, error) {
	branches := make(map[bson.ObjectID]string, len(i.BranchUpdates))
	for _, item := range i.BranchUpdates {
		id, err := bson.ObjectIDFromHex(item.ConfigID)
		if err != nil || id.IsZero() {
			return nil, errors.Wrapf(imagebuild.ErrInvalidBuildConfigID, "branch update config ID %q", item.ConfigID)
		}
		if _, exists := branches[id]; exists {
			return nil, errors.Wrapf(ErrDuplicateBranchConfigID, "config %s", item.ConfigID)
		}
		branch := strings.TrimSpace(item.DefaultBranch)
		if branch == "" {
			return nil, errors.Wrapf(ErrBlankDefaultBranch, "config %s", item.ConfigID)
		}
		branches[id] = branch
	}
	return branches, nil
}

// CodeRepoOutputObj 构建来源上的代码库
type CodeRepoOutputObj struct {
	// 代码源名称
	Type string `json:"type"`
	// 蓝盾侧仓库别名
	RepoAlias string `json:"repoAlias"`
	// 代码仓库地址
	RepoURL string `json:"repoURL"`
}

// PipelineOutputObj 构建来源上的流水线
type PipelineOutputObj struct {
	// 蓝盾流水线 ID
	PipelineID string `json:"pipelineID"`
}

// BuildSourceOutputObj 应用构建来源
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

// FromModel 从来源模型填充输出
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

// BuildSourceOutput 构建来源响应
type BuildSourceOutput struct {
	// 构建来源
	Data *BuildSourceOutputObj `json:"data"`
}

// BuildConfigDetailOutputObj 单份配置详情（含来源字段）
type BuildConfigDetailOutputObj struct {
	// 构建配置 ID
	ID string `json:"id"`
	// 配置名称
	Name string `json:"name"`
	// 是否为默认配置
	IsDefault bool `json:"isDefault"`
	BuildConfigOutputObj
	// 创建人（迁移配置可为空）
	Creator string `json:"creator"`
	// 最近一次修改人（迁移配置可为空）
	Updater string `json:"updater"`
}

// FromModel 从合成视图填充输出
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

// BuildConfigOutput 单份配置响应
type BuildConfigOutput struct {
	// 构建配置详情
	Data *BuildConfigDetailOutputObj `json:"data"`
}

// ListBuildConfigsOutput 配置列表响应（默认在前）
type ListBuildConfigsOutput struct {
	// 构建配置列表
	Data []*BuildConfigDetailOutputObj `json:"data"`
}
