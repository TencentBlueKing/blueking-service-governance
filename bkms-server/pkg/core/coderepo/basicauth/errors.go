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

package basicauth

import "github.com/pkg/errors"

// 账密代码库错误
var (
	// ErrRepositoryNotFound 代码库不存在
	ErrRepositoryNotFound = errors.New("basic auth code repository not found")
	// ErrAliasInvalid 无法由仓库地址生成别名
	ErrAliasInvalid = errors.New("cannot derive code repository alias from url")
	// ErrUsernameRequired 填写了密码但未填写账号
	ErrUsernameRequired = errors.New("repository username is required when password is given")
	// ErrPasswordRequired 填写或修改账号时未填写密码
	ErrPasswordRequired = errors.New("repository password is required when username is given or changed")
)
