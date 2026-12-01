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

import "github.com/pkg/errors"

// 代码源错误
var (
	// ErrProviderNotFound 代码源不存在或未启用
	ErrProviderNotFound = errors.New("source provider not found")
	// ErrInvalidURL 仓库地址不合法
	ErrInvalidURL = errors.New("invalid repository url")
	// ErrAuthFailed 未提供凭证、凭证错误或无权访问
	ErrAuthFailed = errors.New("repository authentication failed")
	// ErrUnreachable 无法访问仓库
	ErrUnreachable = errors.New("repository is unreachable")
	// ErrUnsupported 代码源不支持该操作
	ErrUnsupported = errors.New("operation is not supported by the source provider")
)
