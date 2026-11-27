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

// Repo 要访问的代码仓库，可以尚未保存
type Repo struct {
	// Provider 代码源
	Provider Provider
	// URL 仓库 HTTP(S) 地址
	URL string
	// Auth 仓库账号密码，为空时匿名访问
	Auth *BasicAuth
}

// BasicAuth 仓库账号密码
type BasicAuth struct {
	Username string
	Password string
}
