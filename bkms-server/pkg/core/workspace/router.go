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

package workspace

import (
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

// WorkspaceHandler contains views required by workspace Gin routes.
type WorkspaceHandler interface {
	// 查询
	ListWorkspaces(c *gin.Context)
	ListWorkspacesOverview(c *gin.Context)
	GetWorkspace(c *gin.Context)
	GetWorkspaceImageRegistryCredential(c *gin.Context)
	GetUserStatistics(c *gin.Context)
	// 创建与更新
	CreateWorkspace(c *gin.Context)
	UpdateWorkspaceInfo(c *gin.Context)
	// 角色管理
	ListWorkspaceRoles(c *gin.Context)
	CreateWorkspaceRole(c *gin.Context)
	UpdateWorkspaceRole(c *gin.Context)
	DeleteWorkspaceRole(c *gin.Context)
	// 成员管理
	ListWorkspaceRoleUsers(c *gin.Context)
	AddWorkspaceRoleUser(c *gin.Context)
	RemoveWorkspaceRoleUser(c *gin.Context)
	ListWorkspaceUsers(c *gin.Context)
	RemoveWorkspaceUser(c *gin.Context)
	ListWorkspaceEnvDeployers(c *gin.Context)
	// 状态与删除
	SetWorkspaceState(c *gin.Context)
	DeleteWorkspace(c *gin.Context)
	// 关联资源
	ListWorkspaceLinkedSystemRes(c *gin.Context)
	DisableWorkspaceLinkedSystemRes(c *gin.Context)

	// 组件管理
	CreateWorkspaceComponent(c *gin.Context)
	PatchWorkspaceComponent(c *gin.Context)
	DeleteWorkspaceComponent(c *gin.Context)
	ListWorkspaceComponents(c *gin.Context)
}

// Register registers Gin workspace routes.
func Register(rg *gin.RouterGroup, h WorkspaceHandler) {
	// 查询
	rg.GET("/workspaces", h.ListWorkspaces)
	rg.GET("/workspaces-overview", h.ListWorkspacesOverview)
	rg.GET("/workspaces/:workspaceID", h.GetWorkspace)
	rg.GET("/workspaces/:workspaceID/image-registry/credential", h.GetWorkspaceImageRegistryCredential)
	rg.GET("/user-statistics", h.GetUserStatistics)

	// 创建与更新
	rg.POST("/workspaces", h.CreateWorkspace)
	rg.PUT("/workspaces/:workspaceID/info", h.UpdateWorkspaceInfo)

	// 角色管理
	rg.GET("/workspaces/:workspaceID/roles", h.ListWorkspaceRoles)
	rg.POST("/workspaces/:workspaceID/roles", h.CreateWorkspaceRole)
	rg.PUT("/workspaces/:workspaceID/roles/:roleCode", h.UpdateWorkspaceRole)
	rg.DELETE("/workspaces/:workspaceID/roles/:roleCode", h.DeleteWorkspaceRole)

	// 成员管理
	rg.GET("/workspaces/:workspaceID/roles/:roleCode/users", h.ListWorkspaceRoleUsers)
	rg.POST("/workspaces/:workspaceID/roles/:roleCode/users", h.AddWorkspaceRoleUser)
	rg.DELETE("/workspaces/:workspaceID/roles/:roleCode/users/:userID", h.RemoveWorkspaceRoleUser)
	// 按成员查看角色
	rg.GET("/workspaces/:workspaceID/users", h.ListWorkspaceUsers)
	// 退出空间：移出该用户在空间内的全部角色
	rg.DELETE("/workspaces/:workspaceID/users/:userID", h.RemoveWorkspaceUser)
	// 各标准环境的可部署人员
	rg.GET("/workspaces/:workspaceID/env-deployers", h.ListWorkspaceEnvDeployers)

	// 状态与删除
	rg.PATCH("/workspaces/:workspaceID/state", h.SetWorkspaceState)
	rg.DELETE("/workspaces/:workspaceID", h.DeleteWorkspace)

	// 关联资源（未启用 enableLinkedSystemResStateChange 时返回未启用错误）
	linkedRes := rg.Group("", ginutils.RequireLinkedSystemResStateChange())
	linkedRes.GET("/workspaces/:workspaceID/linked-system-resources", h.ListWorkspaceLinkedSystemRes)
	linkedRes.POST("/workspaces/:workspaceID/linked-system-resources/disable", h.DisableWorkspaceLinkedSystemRes)

	// 组件管理
	// 添加工作空间组件
	rg.POST("/workspaces/:workspaceID/components", h.CreateWorkspaceComponent)
	// 更新工作空间组件
	rg.PATCH("/workspaces/:workspaceID/components/:compName", h.PatchWorkspaceComponent)
	// 删除工作空间组件
	rg.DELETE("/workspaces/:workspaceID/components/:compName", h.DeleteWorkspaceComponent)
	// 获取工作空间组件列表
	rg.GET("/workspaces/:workspaceID/components", h.ListWorkspaceComponents)
}
