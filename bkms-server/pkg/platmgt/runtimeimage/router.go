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

import "github.com/gin-gonic/gin"

// Handler contains views required by platform runtime image Gin routes.
type Handler interface {
	ListPlatRuntimeImages(c *gin.Context)
	CreatePlatRuntimeImage(c *gin.Context)
	UpdatePlatRuntimeImage(c *gin.Context)
	ListPlatRuntimeImageUsages(c *gin.Context)
	DeletePlatRuntimeImage(c *gin.Context)
	SyncPlatRuntimeImage(c *gin.Context)
	ListPlatRuntimeImageTags(c *gin.Context)
}

// Register 注册平台基础镜像管理路由，仅平台管理员可访问
func Register(rg *gin.RouterGroup, h Handler, middleware gin.HandlerFunc) {
	group := rg.Group("/plat-mgt/runtime-images")
	group.Use(middleware)
	group.GET("", h.ListPlatRuntimeImages)
	group.POST("", h.CreatePlatRuntimeImage)
	group.PUT("/:imageID", h.UpdatePlatRuntimeImage)
	group.GET("/:imageID/usages", h.ListPlatRuntimeImageUsages)
	group.DELETE("/:imageID", h.DeletePlatRuntimeImage)
	group.POST("/:imageID/sync", h.SyncPlatRuntimeImage)
	group.GET("/:imageID/tags", h.ListPlatRuntimeImageTags)
}
