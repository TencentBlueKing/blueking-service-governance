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

// Package serializer defines Gin input and output serializers for app config file APIs.
package serializer

import (
	"regexp"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	yamlutil "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/yaml"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		if err := v.RegisterValidation("app_config_file_name", validateAppConfigFileName); err != nil {
			panic("failed to register app_config_file_name validator: " + err.Error())
		}
	}
}

func validateAppConfigFileName(fl validator.FieldLevel) bool {
	return appConfigFileNamePattern.MatchString(fl.Field().String())
}

var appConfigFileNamePattern = regexp.MustCompile("^[a-zA-Z0-9_.-]+$")

// AppURIInput is the path input for APIs scoped by application.
type AppURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
}

// AppConfigFileURIInput is the path input for one app config file.
type AppConfigFileURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
	// 应用配置文件 ID
	ID string `uri:"id" binding:"required,mongodb"`
}

// AppConfigFileObjectID returns the bound app config file ID as ObjectID.
func (i AppConfigFileURIInput) AppConfigFileObjectID() (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(i.ID)
	if err != nil {
		return bson.ObjectID{}, errors.Wrap(err, "parse app config file ID")
	}
	return id, nil
}

// AppConfigFileVersionURIInput is the path input for one app config file version.
type AppConfigFileVersionURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
	// 版本记录 ID
	ID string `uri:"id" binding:"required,mongodb"`
}

// VersionObjectID returns the bound version ID as ObjectID.
func (i AppConfigFileVersionURIInput) VersionObjectID() (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(i.ID)
	if err != nil {
		return bson.ObjectID{}, errors.Wrap(err, "parse version ID")
	}
	return id, nil
}

// BSCPAppConfigFileConfig is the JSON representation of a BSCP config reference.
type BSCPAppConfigFileConfig struct {
	// BSCP 业务 ID
	BizID string `json:"bizID" binding:"required"`
	// BSCP 服务 ID
	ServiceID string `json:"serviceID" binding:"required"`
	// BSCP 配置 ID
	ID string `json:"id" binding:"required"`
}

// CreateAppConfigFileInput is the JSON body for creating an app config file.
type CreateAppConfigFileInput struct {
	// 应用配置文件名称，仅支持数字、字母、下划线(_)、中划线(-)、点(.)，长度 1-64 之间。
	// todo 兼容前端用特性环境内部名（feat-{appID}-{n}）创建 overlay。
	Name string `json:"name" binding:"required,min=1,max=64,app_config_file_name"`
	// 应用配置文件类型，普通或覆盖层
	Type string `json:"type" binding:"required,oneof=normal overlay"`
	// 基础应用配置文件 ID，仅当 type 是 overlay 时为必填，在 handler 中做业务校验
	BaseAppConfigFileID string `json:"baseAppConfigFileID"`
	// 内容来源，可选本地（local）或 bscp
	ContentSourceType string `json:"contentSourceType" binding:"required,oneof=local bscp"`
	// 当 contentSourceType 为 bscp 时，bscpConfig 为必填
	BscpConfig *BSCPAppConfigFileConfig `json:"bscpConfig,omitempty"`
	// 环境名称，可选。为空表示应用级别配置，非空表示特定环境的配置
	EnvName *string `json:"envName,omitempty"`
	// 文件格式，可选 yaml 或 taf
	FileFormat string `json:"fileFormat" binding:"required,oneof=yaml taf"`
	// 版本描述
	Description string `json:"description"`
}

// UpdateAppConfigFileInput is the JSON body for updating app config file metadata.
// 文件名不属于本接口。Helm 编辑表单走 PUT /app-config-file-defs/:id/helm-file。
type UpdateAppConfigFileInput struct {
	// 基础应用配置文件 ID，仅当 type 是 overlay 时生效
	BaseAppConfigFileID string `json:"baseAppConfigFileID"`
	// 当 contentSourceType 为 bscp 时，bscpConfig 为必填
	BscpConfig *BSCPAppConfigFileConfig `json:"bscpConfig,omitempty"`
	// 版本描述
	Description string `json:"description"`
	// 编辑开始时的当前版本号，用于乐观锁冲突检测
	CurrentVersion *int64 `json:"currentVersion,omitempty"`
}

// ListAppConfigFilesQueryInput is the query input for listing app config files.
type ListAppConfigFilesQueryInput struct {
	// 按文件类型过滤，仅展示指定类型（normal/overlay)
	Type *string `form:"type" binding:"omitempty,oneof=normal overlay"`
	// 按环境名称过滤，可选。为空表示不过滤
	EnvName *string `form:"envName"`
}

// UpdateAppConfigFileContentInput is the JSON body for updating content.
type UpdateAppConfigFileContentInput struct {
	// 应用配置文件 content
	Content string `json:"content"`
	// 版本描述
	Description string `json:"description"`
	// 编辑开始时的当前版本号，用于乐观锁冲突检测
	CurrentVersion *int64 `json:"currentVersion,omitempty"`
}

// UpdateAppConfigFileOverlayContentInput is the JSON body for updating overlay content.
type UpdateAppConfigFileOverlayContentInput struct {
	// 应用配置文件 overlayContent
	OverlayContent string `json:"overlayContent"`
	// 版本描述
	Description string `json:"description"`
	// 编辑开始时的当前版本号，用于乐观锁冲突检测
	CurrentVersion *int64 `json:"currentVersion,omitempty"`
}

// PreviewOverlayMergeInput is the JSON body for previewing overlay merge result.
type PreviewOverlayMergeInput struct {
	// 覆盖内容（YAML 格式）
	OverlayContent string `json:"overlayContent"`
}

// AppConfigFileEmptyOutput is the JSON response for APIs that return no data.
type AppConfigFileEmptyOutput struct{}

// AppConfigFileOutputObj is the JSON representation of an app config file.
type AppConfigFileOutputObj struct {
	// 应用配置文件 ID
	ID string `json:"id"`
	// 配置文件定义 ID
	DefID string `json:"defID,omitempty"`
	// 文件名称
	Name string `json:"name"`
	// 文件类型
	Type string `json:"type"`
	// 文件内容来源
	ContentSourceType string `json:"contentSourceType"`
	// 基础应用配置文件 ID，可能为空
	BaseAppConfigFileID string `json:"baseAppConfigFileID,omitempty"`
	// 仅当 contentSourceType 为 bscp 时，bscpConfig 才有值
	BscpConfig *BSCPAppConfigFileConfig `json:"bscpConfig,omitempty"`
	// 环境名称，为空表示应用级别配置，非空表示特定环境的配置
	EnvName string `json:"envName"`
	// 文件格式
	FileFormat string `json:"fileFormat"`
	// 当前生效版本号
	CurrentVersion int64 `json:"currentVersion"`
	// 当前生效版本最后修改人
	Updater string `json:"updater"`
	// 当前生效版本最后修改时间，RFC3339 格式
	UpdatedAt string `json:"updatedAt"`
}

// FromModel fills output fields from an app config file model, name 从 def 传入。
func (o *AppConfigFileOutputObj) FromModel(obj appcfg.AppConfigFile, name string) *AppConfigFileOutputObj {
	*o = AppConfigFileOutputObj{
		ID:                obj.ID.Hex(),
		Name:              name,
		Type:              string(obj.Type),
		ContentSourceType: string(obj.ContentSourceType),
		EnvName:           obj.EnvName,
		FileFormat:        string(obj.GetConfigFormat()),
		CurrentVersion:    obj.CurrentVersion,
		Updater:           obj.Updater,
		UpdatedAt:         obj.UpdatedAt.Format(time.RFC3339),
	}
	if !obj.DefID.IsZero() {
		o.DefID = obj.DefID.Hex()
	}
	if obj.BaseAppConfigFileID != nil {
		o.BaseAppConfigFileID = obj.BaseAppConfigFileID.Hex()
	}
	if obj.BSCPConfig != nil {
		o.BscpConfig = &BSCPAppConfigFileConfig{
			BizID:     obj.BSCPConfig.BizID,
			ServiceID: obj.BSCPConfig.ServiceID,
			ID:        obj.BSCPConfig.ConfigID,
		}
	}
	return o
}

// CreateAppConfigFileOutput is the JSON response for creating an app config file.
type CreateAppConfigFileOutput struct {
	// 所创建的对象详情
	Item *AppConfigFileOutputObj `json:"item"`
}

// UpdateAppConfigFileOutput is the JSON response for updating app config file metadata.
type UpdateAppConfigFileOutput struct {
	// 所修改的对象详情
	Item *AppConfigFileOutputObj `json:"item"`
}

// ListAppConfigFilesOutput is the JSON response for listing app config files.
type ListAppConfigFilesOutput struct {
	// 应用配置文件列表
	Items []*AppConfigFileOutputObj `json:"items"`
}

// BaseContentInfoOutputObj provides base content information for overlay files.
type BaseContentInfoOutputObj struct {
	// 基础文件 ID
	HolderID string `json:"holderID"`
	// 基础文件名称，仅供展示用
	HolderName string `json:"holderName"`
	// 基础文件的内容来源
	HolderContentSourceType string `json:"holderContentSourceType"`
	// 基础文件内容
	Content string `json:"content"`
	// 基础文件是否是另一个文件
	IsFromAnotherFile bool `json:"isFromAnotherFile"`
}

// GetAppConfigFileDetailsOutput is the JSON response for app config file details.
type GetAppConfigFileDetailsOutput struct {
	// 可编辑字段，有效值为 "none"、"content"、"overlayContent"
	EditableContentField string `json:"editableContentField"`
	// 内容，通常在文件类型为 normal 时有值
	Content *string `json:"content,omitempty"`
	// 覆盖层内容，通常在文件类型为 overlay 时有值
	OverlayContent *string `json:"overlayContent,omitempty"`
	// 基础文件信息
	BaseContentInfo *BaseContentInfoOutputObj `json:"baseContentInfo,omitempty"`
	// 当前生效版本号
	CurrentVersion int64 `json:"currentVersion"`
	// 当前生效版本最后修改人
	Updater string `json:"updater"`
	// 当前生效版本最后修改时间，RFC3339 格式
	UpdatedAt string `json:"updatedAt"`
}

// ArrgResultItemOutputObj stores one arrangement validation result.
type ArrgResultItemOutputObj struct {
	// 编排状态，可能是 configured 或 skipped
	Status string `json:"status"`
	// 如果状态为 skipped，本字段将提供具体原因
	SkippedReason string `json:"skippedReason"`
}

// ValidateArrgValuesYAMLOutputObj is the JSON representation of arrangement results.
type ValidateArrgValuesYAMLOutputObj struct {
	WorkloadImage *ArrgResultItemOutputObj `json:"workloadImage"`
	IngressDomain *ArrgResultItemOutputObj `json:"ingressDomain"`
}

// UpdateAppConfigFileContentOutput is the JSON response for updating content or overlay content.
type UpdateAppConfigFileContentOutput struct {
	// 完整 values 内容
	CompiledContent string `json:"compiledContent"`
	// 基于新的 values 内容产生的编排结果
	ArrgData *ValidateArrgValuesYAMLOutputObj `json:"arrgData"`
}

// OverlayChangeOutputObj is one modified YAML path after overlay merge.
type OverlayChangeOutputObj struct {
	// YAML 路径。简单 key 用点号，例如 image.tag；含特殊字符的 key 用引号编码，
	// 例如 annotations["nginx.ingress.kubernetes.io/rewrite-target"]；数组按索引比较，下标形如 env[0].name
	// （added/changed 对应合并结果中的下标，removed 对应 base 中被移除的下标）。
	Path string `json:"path"`
	// 变更类型
	// Enums: added, changed, removed
	Op string `json:"op" enums:"added,changed,removed"`
	// 合并结果中的起始行号（1-based）；removed 项通常为空
	StartLine *int `json:"startLine,omitempty"`
	// 合并结果中的结束行号（1-based）；removed 项通常为空
	EndLine *int `json:"endLine,omitempty"`
}

// PreviewOverlayMergeOutput is the JSON response for preview overlay merge.
type PreviewOverlayMergeOutput struct {
	// 合并后的完整配置内容
	Data string `json:"data"`
	// 相对 base 的结构化修改项，供前端在完整 values 视图中高亮。
	// 仅 YAML 格式会计算；无差异或其他格式（如 TAF）时为空数组。
	Changes []OverlayChangeOutputObj `json:"changes"`
}

// NewPreviewOverlayMergeOutput builds PreviewOverlayMergeOutput from merge result.
func NewPreviewOverlayMergeOutput(compiledContent string, changes []yamlutil.Change) PreviewOverlayMergeOutput {
	items := make([]OverlayChangeOutputObj, 0, len(changes))
	for _, change := range changes {
		item := OverlayChangeOutputObj{
			Path: change.Path,
			Op:   string(change.Op),
		}
		if change.StartLine > 0 {
			start, end := change.StartLine, change.EndLine
			item.StartLine = &start
			item.EndLine = &end
		}
		items = append(items, item)
	}
	return PreviewOverlayMergeOutput{
		Data:    compiledContent,
		Changes: items,
	}
}

// ToVersionListOpt converts query input into version list filters; unset fields are not filtered.
func (i ListAppConfigFileVersionsQueryInput) ToVersionListOpt() (store.Opt, error) {
	opts := []store.Opt{
		whereIfSet("envName", i.EnvName),
		whereIfSet("name", i.Name),
		whereIfSet("version", i.Version),
		whereIfSet("creator", i.Creator),
		store.ContainsIgnoreCase(lo.FromPtr(i.Description), "description"),
	}
	if i.AppConfigFileID != nil && *i.AppConfigFileID != "" {
		id, err := bson.ObjectIDFromHex(*i.AppConfigFileID)
		if err != nil {
			return nil, errors.Wrap(err, "parse appConfigFileID")
		}
		opts = append(opts, appcfg.VersionsByFile(id))
	}
	return store.Combine(opts...), nil
}

// whereIfSet 在 value 非 nil 时按字段精确匹配，否则不产生条件
func whereIfSet[V any](field string, value *V) store.Opt {
	if value == nil {
		return nil
	}
	return store.Where(field, *value)
}
