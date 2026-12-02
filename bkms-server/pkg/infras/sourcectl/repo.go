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

package sourcectl

// Repo 要访问的代码仓库，可以尚未保存。按代码源的 spec 只填写其中一种访问方式：
//   - bare_git：Auth，为空时匿名访问
//   - bkci_git：BkCI，通过蓝盾接口访问已登记到蓝盾的代码库
//   - OAuth 类代码源（预留）：尚未支持
type Repo struct {
	// Provider 代码源
	Provider Provider
	// URL 仓库 HTTP(S) 地址
	URL string
	// Auth 仓库账号密码
	Auth *BasicAuth
	// BkCI 蓝盾代码库
	BkCI *BkCIRepoRef
}

// BasicAuth 仓库账号密码
type BasicAuth struct {
	Username string
	Password string
}

// BkCIRepoIDType 蓝盾代码库标识类型，即蓝盾分支 / Tag 接口的 repositoryType 参数
type BkCIRepoIDType string

const (
	// BkCIRepoIDTypeID 蓝盾代码库 Hash ID
	BkCIRepoIDTypeID BkCIRepoIDType = "ID"
	// BkCIRepoIDTypeName 蓝盾代码库别名
	BkCIRepoIDTypeName BkCIRepoIDType = "NAME"
)

// BkCIRepoRef 蓝盾项目下的代码库
type BkCIRepoRef struct {
	// ProjectCode 蓝盾项目 Code
	ProjectCode string
	// ID 代码库 Hash ID 或别名，由 IDType 决定
	ID string
	// IDType 标识类型
	IDType BkCIRepoIDType
}
