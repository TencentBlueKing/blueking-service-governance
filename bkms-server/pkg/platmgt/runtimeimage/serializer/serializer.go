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

// Package serializer defines Gin input and output serializers for platform runtime image APIs.
package serializer

import (
	"time"

	"github.com/samber/lo"

	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
	imageserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// ImageIDPath 单个平台基础镜像路由的 URI 参数
type ImageIDPath struct {
	ImageID string `uri:"imageID" binding:"required"`
}

// ListPlatRuntimeImagesQuery 查询平台基础镜像列表的 Query 参数
type ListPlatRuntimeImagesQuery struct {
	Type    string `form:"type" binding:"required,oneof=builder runner"`
	Keyword string `form:"keyword"`
}

// CreatePlatRuntimeImageInput 添加平台基础镜像的请求体
type CreatePlatRuntimeImageInput struct {
	Type        string `json:"type" binding:"required,oneof=builder runner"`
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

// UpdatePlatRuntimeImageInput 编辑平台基础镜像描述的请求体
type UpdatePlatRuntimeImageInput struct {
	Description string `json:"description"`
}

// DeletePlatRuntimeImageQuery 删除前需要完整输入该条记录的镜像仓库名
type DeletePlatRuntimeImageQuery struct {
	Name string `form:"name" binding:"required"`
}

// PlatRuntimeImageOutput 平台基础镜像信息（附带本地快照 Tag 数量与同步状态）
type PlatRuntimeImageOutput struct {
	ID             string                                       `json:"id"`
	Type           string                                       `json:"type"`
	Name           string                                       `json:"name"`
	Description    string                                       `json:"description"`
	TagCount       int64                                        `json:"tagCount"`
	SnapshotStatus *imageserializer.SnapshotStatusInfoOutputObj `json:"snapshotStatus"`
	CreatedAt      time.Time                                    `json:"createdAt"`
	UpdatedAt      time.Time                                    `json:"updatedAt"`
}

// ListPlatRuntimeImagesResponse 查询平台基础镜像列表响应
type ListPlatRuntimeImagesResponse struct {
	Data []*PlatRuntimeImageOutput `json:"data"`
}

// ListPlatRuntimeImageUsagesResponse 每个引用应用一条，包含该应用下所有命中的构建配置
type ListPlatRuntimeImageUsagesResponse struct {
	Data []workloadruntime.ImageUsage `json:"data"`
}

// PlatRuntimeImageResponse 单个平台基础镜像响应
type PlatRuntimeImageResponse struct {
	Data *PlatRuntimeImageOutput `json:"data"`
}

// NewPlatRuntimeImageOutput 把目录记录、Tag 数量和快照状态投影成接口输出
func NewPlatRuntimeImageOutput(item workloadruntime.ImageWithStatus) *PlatRuntimeImageOutput {
	return &PlatRuntimeImageOutput{
		ID:             item.Image.ID,
		Type:           string(item.Image.Type),
		Name:           item.Image.Name,
		Description:    item.Image.Description,
		TagCount:       item.TagCount,
		SnapshotStatus: new(imageserializer.SnapshotStatusInfoOutputObj).FromModel(item.SnapshotStatus),
		CreatedAt:      item.Image.CreatedAt,
		UpdatedAt:      item.Image.UpdatedAt,
	}
}

// NewOrderedTagsOutput 把自然降序后的全量 Tag 快照投影成列表响应
func NewOrderedTagsOutput(res *workloadruntime.OrderedTagsResult) imageserializer.ListRuntimeImageTagsOutput {
	return imageserializer.ListRuntimeImageTagsOutput{
		Data: &imageserializer.PaginatedRuntimeImageTagOutputObjs{
			Count: res.Total,
			Results: lo.Map(res.Items, func(s snapshot.Image, _ int) *imageserializer.RuntimeImageTagOutputObj {
				return new(imageserializer.RuntimeImageTagOutputObj).FromModel(s)
			}),
			SnapshotStatus: new(imageserializer.SnapshotStatusInfoOutputObj).FromModel(res.SnapshotStatus),
		},
	}
}
