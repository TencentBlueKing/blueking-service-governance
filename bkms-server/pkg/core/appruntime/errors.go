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

package appruntime

import (
	"github.com/pkg/errors"
)

// 技术栈与框架配置校验错误 sentinel，供调用方用 errors.Is 匹配。
var (
	ErrUnknownAppType        = errors.New("unknown app type")
	ErrUnknownFramework      = errors.New("unknown framework")
	ErrUnknownLanguage       = errors.New("unknown language")
	ErrInvalidCombination    = errors.New("invalid framework/language combination")
	ErrUnexpectedStackFields = errors.New("helm/agones must not carry language or framework")
	ErrUnknownConfigVersion  = errors.New("unknown frameworkConfigVersion")
	ErrMissingConfigVersion  = errors.New("frameworkConfigVersion is missing")
)
