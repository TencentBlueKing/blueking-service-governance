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

package coderepo

import "github.com/gin-gonic/gin"

// Handler 代码库路由所需的视图方法
type Handler interface {
	// TestConnectivity 测试代码库连通性
	TestConnectivity(c *gin.Context)
	// ListRefs 查询未保存代码库的分支或 Tag
	ListRefs(c *gin.Context)
	// List 列出已登记的代码库
	List(c *gin.Context)
	// ListSourceProviders 列出已启用的代码源
	ListSourceProviders(c *gin.Context)
}

// Register 注册代码库路由
func Register(rg *gin.RouterGroup, h Handler) {
	rg.POST("/workspaces/:workspaceID/code-repositories/connectivity-test", h.TestConnectivity)
	rg.POST("/workspaces/:workspaceID/code-repositories/refs", h.ListRefs)
	rg.GET("/workspaces/:workspaceID/code-repositories", h.List)
	rg.GET("/code-repositories/source-providers", h.ListSourceProviders)
}
