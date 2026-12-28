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

package overview

import "github.com/gin-gonic/gin"

// Handler 包含平台运营概览与集群资源使用情况路由所需的视图方法
type Handler interface {
	// GetStatistics 获取平台基础资源统计（空间/应用/环境/集群数量，仅查 DB）
	GetStatistics(c *gin.Context)
	// ListClusterCapacities 获取所有被环境绑定的集群的资源容量与使用情况列表
	ListClusterCapacities(c *gin.Context)
	// GetClusterCapacity 获取平台视角下单个绑定集群的资源容量、使用情况及绑定环境列表
	GetClusterCapacity(c *gin.Context)
	// ListWorkspaceResourceUsages 获取各空间的应用/环境/实例数及 CPU/内存 Requests & Limits 用量列表
	ListWorkspaceResourceUsages(c *gin.Context)
}

// Register 注册平台运营概览与集群资源使用情况路由
func Register(rg *gin.RouterGroup, h Handler, middleware gin.HandlerFunc) {
	group := rg.Group("/plat-mgt")
	group.Use(middleware)
	// 平台基础资源数量统计
	group.GET("/statistics", h.GetStatistics)
	// 平台绑定集群的资源使用情况列表
	group.GET("/cluster-capacities", h.ListClusterCapacities)
	// 平台单个绑定集群的资源使用情况详情
	group.GET("/cluster-capacities/:clusterID", h.GetClusterCapacity)
	// 各空间的应用总数与资源申请量列表
	group.GET("/workspaces/resource-usages", h.ListWorkspaceResourceUsages)
}
