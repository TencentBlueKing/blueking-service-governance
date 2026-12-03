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

// Package coderepo 工作空间的代码库：按登记方与凭证持有方分为几类，各自存储，由本包统一入口。
// 访问仓库由 sourcectl 完成，登记到蓝盾由 bkintegrations/bkci 完成
package coderepo

import (
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// Kind 代码库类别：谁登记、凭证由谁持有
type Kind string

const (
	// KindManaged bkms 登记的账密代码库：凭证由 bkms 持有，保存在 code_repositories；
	// 有凭证时同步登记到蓝盾（bkci_repositories），供蓝盾流水线构建
	KindManaged Kind = "basic_auth"
	// KindBkCI 蓝盾登记的代码库：以 OAuth 关联，凭证由蓝盾持有，只保存在 bkci_repositories
	KindBkCI Kind = "bkci"
	// KindOAuth bkms 自己 OAuth 授权的代码库，预留，尚未支持
	KindOAuth Kind = "oauth"
)

// kindsBySpec 代码源 spec -> 代码库类别
var kindsBySpec = map[string]Kind{
	config.SourceProviderSpecBareGit: KindManaged,
	config.SourceProviderSpecBkCIGit: KindBkCI,
}

// KindOf 代码源对应的代码库类别
func KindOf(provider sourcectl.Provider) (Kind, error) {
	kind, ok := kindsBySpec[provider.Spec]
	if !ok {
		return "", errors.Wrapf(sourcectl.ErrUnsupported, "code repository of spec %s", provider.Spec)
	}
	return kind, nil
}

// resolveProvider 按名称取代码源及其代码库类别，为空或历史取值时取默认代码源
func resolveProvider(name string) (sourcectl.Provider, Kind, error) {
	provider, err := sourcectl.Resolve(name)
	if err != nil {
		return sourcectl.Provider{}, "", errors.Wrapf(err, "resolve source provider %q", name)
	}
	kind, err := KindOf(provider)
	if err != nil {
		return sourcectl.Provider{}, "", errors.Wrapf(err, "source provider %s", provider.Name)
	}
	return provider, kind, nil
}
