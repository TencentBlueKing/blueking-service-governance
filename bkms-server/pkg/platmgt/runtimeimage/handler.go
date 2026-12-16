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

package runtimeimage

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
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

// Handler 处理平台基础镜像管理接口请求
type Handler struct {
	registry *storereg.Registry
}

// Register 注册平台基础镜像管理路由，仅平台管理员可访问
func Register(rg *gin.RouterGroup, registry *storereg.Registry, middleware gin.HandlerFunc) {
	h := &Handler{registry: registry}
	group := rg.Group("/plat-mgt/runtime-images", middleware)
	group.GET("", h.ListPlatRuntimeImages)
	group.POST("", h.CreatePlatRuntimeImage)
	group.PUT("/:imageID", h.UpdatePlatRuntimeImage)
	group.GET("/:imageID/usages", h.ListPlatRuntimeImageUsages)
	group.DELETE("/:imageID", h.DeletePlatRuntimeImage)
	group.POST("/:imageID/sync", h.SyncPlatRuntimeImage)
	group.GET("/:imageID/tags", h.ListPlatRuntimeImageTags)
}

// ListPlatRuntimeImages 查询平台基础镜像列表
//
//	@ID			ListPlatRuntimeImages
//	@Summary	查询平台基础镜像列表
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		type	query		string	true	"镜像类型：builder / runner"
//	@Param		keyword	query		string	false	"搜索关键字"
//	@Success	200		{object}	ListPlatRuntimeImagesResponse
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images [get]
func (h *Handler) ListPlatRuntimeImages(c *gin.Context) {
	var query ListPlatRuntimeImagesQuery
	if err := ginutils.BindQuery(c, &query); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	items, err := h.mgr().ListWithStatus(c.Request.Context(), workloadruntime.ImageType(query.Type), query.Keyword)
	if err != nil {
		bkerrs.AbortWithErr(c, toAPIError(err, "list platform runtime images"))
		return
	}
	ginutils.OK(c, ListPlatRuntimeImagesResponse{Data: lo.Map(items, toImageOutput)})
}

// CreatePlatRuntimeImage 添加平台基础镜像（前置校验远端仓库可达且非空）
//
//	@ID			CreatePlatRuntimeImage
//	@Summary	添加平台基础镜像
//	@Tags		platmgt
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		body	body		CreatePlatRuntimeImageInput	true	"基础镜像参数"
//	@Success	200		{object}	PlatRuntimeImageResponse
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images [post]
func (h *Handler) CreatePlatRuntimeImage(c *gin.Context) {
	var input CreatePlatRuntimeImageInput
	if err := ginutils.BindJSON(c, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	item, _, err := h.mgr().Create(
		c.Request.Context(), workloadruntime.ImageType(input.Type), input.Name, input.Description,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, toAPIError(err, "create platform runtime image"))
		return
	}
	ginutils.OK(c, PlatRuntimeImageResponse{Data: toImageOutput(*item, 0)})
}

// UpdatePlatRuntimeImage 编辑平台基础镜像描述
//
//	@ID			UpdatePlatRuntimeImage
//	@Summary	编辑平台基础镜像描述
//	@Tags		platmgt
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		imageID	path		string						true	"基础镜像 ID"
//	@Param		body	body		UpdatePlatRuntimeImageInput	true	"描述信息"
//	@Success	204		{object}	nil
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images/{imageID} [put]
func (h *Handler) UpdatePlatRuntimeImage(c *gin.Context) {
	var path ImageIDPath
	var input UpdatePlatRuntimeImageInput
	if err := ginutils.BindURIJSON(c, &path, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if err := h.mgr().UpdateDescription(c.Request.Context(), path.ImageID, input.Description); err != nil {
		bkerrs.AbortWithErr(c, toAPIError(err, "update platform runtime image description"))
		return
	}
	ginutils.NoContent(c)
}

// ListPlatRuntimeImageUsages 查询引用指定基础镜像的应用与构建配置
//
//	@ID			ListPlatRuntimeImageUsages
//	@Summary	查询平台基础镜像的应用引用
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		imageID	path		string	true	"基础镜像 ID"
//	@Success	200		{object}	ListPlatRuntimeImageUsagesResponse
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images/{imageID}/usages [get]
func (h *Handler) ListPlatRuntimeImageUsages(c *gin.Context) {
	// 只接受目录 ID，不能由调用方指定任意镜像地址
	var path ImageIDPath
	if err := ginutils.BindURI(c, &path); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 按需查询引用详情，查询失败不能降级为空列表
	items, err := h.mgr().ListUsages(c.Request.Context(), path.ImageID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "list usages of platform runtime image %s", path.ImageID))
		return
	}

	// 同一应用的多份构建配置已合并，列表长度即引用应用数
	ginutils.OK(c, ListPlatRuntimeImageUsagesResponse{Data: items})
}

// DeletePlatRuntimeImage 删除未被应用构建配置引用的基础镜像目录记录
//
//	@ID			DeletePlatRuntimeImage
//	@Summary	删除未被引用的平台基础镜像
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		imageID	path		string	true	"基础镜像 ID"
//	@Param		name	query		string	true	"确认删除的完整镜像仓库地址，不含 Tag"
//	@Success	204		{object}	nil
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images/{imageID} [delete]
func (h *Handler) DeletePlatRuntimeImage(c *gin.Context) {
	// 记录 ID 与确认名称均必填
	var path ImageIDPath
	var query DeletePlatRuntimeImageQuery
	if err := ginutils.BindURIQuery(c, &path, &query); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 弹窗打开后可能出现新引用，删除时以最新的构建配置为准
	if err := h.mgr().Delete(c.Request.Context(), path.ImageID, query.Name); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "delete platform runtime image %s", path.ImageID),
			bkerrs.WhenIs(workloadruntime.ErrRuntimeImageNameMismatch, bkerrs.ErrCodeInvalidArgument,
				i18n.Msg("the repository name does not match the selected base image")),
			bkerrs.WhenIs(workloadruntime.ErrRuntimeImageInUse, bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("this base image is used by an application build configuration and cannot be deleted")),
		)
		return
	}

	// 仅目录记录被移除，远端镜像与 Tag 快照不变
	ginutils.NoContent(c)
}

// SyncPlatRuntimeImage 手动同步基础镜像 Tag 快照
//
//	@ID			SyncPlatRuntimeImage
//	@Summary	同步平台基础镜像 Tag 快照
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		imageID	path		string	true	"基础镜像 ID"
//	@Success	200		{object}	imageserializer.RefreshAppImagesOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images/{imageID}/sync [post]
func (h *Handler) SyncPlatRuntimeImage(c *gin.Context) {
	var path ImageIDPath
	if err := ginutils.BindURI(c, &path); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	syncRes, err := h.mgr().Sync(c.Request.Context(), path.ImageID)
	if err != nil {
		bkerrs.AbortWithErr(c, toAPIError(err, "sync platform runtime image tags"))
		return
	}
	ginutils.OK(c, imageserializer.RefreshAppImagesOutput{
		Data: new(imageserializer.RefreshResultInfoOutputObj).FromModel(syncRes),
	})
}

// ListPlatRuntimeImageTags 按自然降序查询基础镜像下的全量 Tag 列表
//
//	@ID			ListPlatRuntimeImageTags
//	@Summary	按自然降序查询平台基础镜像全量 Tag 列表
//	@Tags		platmgt
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		imageID	path		string	true	"基础镜像 ID"
//	@Success	200		{object}	imageserializer.ListRuntimeImageTagsOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/plat-mgt/runtime-images/{imageID}/tags [get]
func (h *Handler) ListPlatRuntimeImageTags(c *gin.Context) {
	var path ImageIDPath
	if err := ginutils.BindURI(c, &path); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 平台管理页只读取全量本地快照，不触发后台初始化
	ordered, err := h.mgr().ListOrderedTags(c.Request.Context(), path.ImageID)
	if err != nil {
		bkerrs.AbortWithErr(c, toAPIError(err, "list platform runtime image tags"))
		return
	}
	ginutils.OK(c, toOrderedTagsOutput(ordered))
}

func (h *Handler) mgr() *workloadruntime.Manager { return workloadruntime.NewManager(h.registry.DB) }

func toImageOutput(item workloadruntime.ImageWithStatus, _ int) *PlatRuntimeImageOutput {
	return &PlatRuntimeImageOutput{
		ID: item.Image.ID, Type: string(item.Image.Type), Name: item.Image.Name,
		Description: item.Image.Description, TagCount: item.TagCount,
		SnapshotStatus: new(imageserializer.SnapshotStatusInfoOutputObj).FromModel(item.SnapshotStatus),
		CreatedAt:      item.Image.CreatedAt, UpdatedAt: item.Image.UpdatedAt,
	}
}

func toOrderedTagsOutput(res *workloadruntime.OrderedTagsResult) imageserializer.ListRuntimeImageTagsOutput {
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

func toAPIError(err error, fallback string) error {
	// 用户可处理的错误使用固定译文，不把底层调用链拼到提示中
	switch {
	case errors.Is(err, workloadruntime.ErrRuntimeImageNotFound):
		return bkerrs.Wrap(err, bkerrs.ErrCodeNotFound, i18n.Msg("runtime image not found"))
	case errors.Is(err, workloadruntime.ErrRuntimeImageAlreadyExists):
		return bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("runtime image already exists"))
	case errors.Is(err, workloadruntime.ErrInvalidRuntimeImage):
		return bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid runtime image parameters"))
	case errors.Is(err, workloadruntime.ErrRemoteRegistryUnreachable):
		return bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("remote image repository is unreachable or timed out"),
		)
	case errors.Is(err, workloadruntime.ErrRemoteRepositoryEmpty):
		return bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("remote image repository has no available tags"))
	default:
		// 内部错误只保留排障上下文，由统一出口返回通用文案
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, fallback)
	}
}
