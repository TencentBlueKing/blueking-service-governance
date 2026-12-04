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

// Package apierrs 把代码库的领域错误映射为 API 错误的规则，供代码库、构建、应用等会保存或访问代码库的 handler 共用。
//
// store 返回的代码库不存在由错误出口按类别转换为 404，不需要规则
package apierrs

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/managed"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// RepositoryCredentialRequired 使用蓝盾构建时，账密代码库没有填写账号密码
var RepositoryCredentialRequired = bkerrs.WhenIs(
	coderepo.ErrRepositoryCredentialRequired,
	bkerrs.ErrCodeInvalidRequest,
	i18n.Msg("repository username and password are required to build with bkci"),
)

// Rules 把用户可修正的代码库错误映射为接口错误，其他错误由错误出口处理
var Rules = bkerrs.Rules(
	bkerrs.WhenIs(sourcectl.ErrProviderNotFound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("this code repository type is not supported")),
	bkerrs.WhenIs(sourcectl.ErrInvalidURL, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("repository URL must be an HTTP(S) URL ending with .git and without embedded credentials")),
	bkerrs.WhenIs(coderepo.ErrAliasRequired, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("code repository alias is required")),
	bkerrs.WhenIs(managed.ErrAliasInvalid, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("cannot derive a code repository alias from the repository URL")),
	bkerrs.WhenIs(managed.ErrUsernameRequired, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("repository username is required when a password is provided")),
	bkerrs.WhenIs(managed.ErrPasswordRequired, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("repository password is required when the username is provided or changed")),
	RepositoryCredentialRequired,
	bkerrs.WhenIs(sourcectl.ErrAuthFailed, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("cannot access the code repository, check the credentials for a private repository")),
	bkerrs.WhenIs(sourcectl.ErrUnreachable, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the code repository is unreachable, check that the repository URL is correct and accessible")),
	bkerrs.WhenIs(sourcectl.ErrUnsupported, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("this operation is not supported for the code repository type")),
)
