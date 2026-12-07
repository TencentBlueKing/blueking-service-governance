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

import "github.com/pkg/errors"

// 代码库错误，由 handler 通过 coderepo/apierrs 的规则转为接口错误
var (
	// ErrAliasRequired 蓝盾代码库未传别名
	ErrAliasRequired = errors.New("code repository alias is required")
	// ErrRepositoryCredentialRequired 账密代码库没有账号密码：蓝盾流水线按别名拉取代码，需要蓝盾凭证
	ErrRepositoryCredentialRequired = errors.New("repository credential is required to build with bkci")
)
