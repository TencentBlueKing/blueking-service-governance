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

// Package sourcectl 代码源接入：按代码源的托管平台类型访问代码仓库，不涉及代码库的存储与工作空间。
// 所有访问仓库的操作（直连 Git、经蓝盾代理等）都由这里的 RepoController 完成
package sourcectl

import (
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/git"
)

// LegacyTypeGitHub 代码库配置 type 的历史取值，实际按 bkci_git 方式处理
const LegacyTypeGitHub = "GitHub"

// legacyNames 代码库配置 type 的历史取值，未配置为代码源时按默认代码源处理
var legacyNames = []string{config.LegacySourceProviderName, LegacyTypeGitHub}

// Provider 代码源，即配置 sourceProviders 中的一项
type Provider = config.SourceProviderConfig

// BasicType 仓库协议
type BasicType string

// BasicTypeGit Git 仓库
const BasicTypeGit BasicType = "git"

// basicTypes spec -> 仓库协议
var basicTypes = map[string]BasicType{
	config.SourceProviderSpecBareGit: BasicTypeGit,
	config.SourceProviderSpecBkCIGit: BasicTypeGit,
}

// BasicTypeOf 代码源的仓库协议，由 spec 决定
func BasicTypeOf(p Provider) BasicType {
	return basicTypes[p.Spec]
}

// Providers 返回已启用的代码源
func Providers() []Provider {
	return lo.Filter(config.G.SourceProviders, func(p Provider, _ int) bool { return p.Enabled })
}

// Default 默认代码源：第一个 bkci_git 代码源，没有时取第一个
func Default() Provider {
	providers := Providers()
	if p, ok := lo.Find(providers, func(p Provider) bool { return p.Spec == config.SourceProviderSpecBkCIGit }); ok {
		return p
	}
	// 配置校验保证至少启用一个代码源
	return providers[0]
}

// Resolve 按名称取代码源，为空或历史取值时取默认代码源
func Resolve(name string) (Provider, error) {
	if p, ok := lo.Find(Providers(), func(p Provider) bool { return p.Name == name }); ok {
		return p, nil
	}
	if name == "" || lo.Contains(legacyNames, name) {
		return Default(), nil
	}
	return Provider{}, errors.Wrapf(ErrProviderNotFound, "source provider %q", name)
}

// ValidateURL 按代码源的仓库协议校验仓库地址格式，不访问网络
func ValidateURL(provider Provider, repoURL string) error {
	switch BasicTypeOf(provider) {
	case BasicTypeGit:
		if err := git.ValidateRepoURL(repoURL); err != nil {
			return errors.Wrapf(ErrInvalidURL, "%v", err)
		}
		return nil
	default:
		return errors.Wrapf(ErrUnsupported, "validate url of spec %s", provider.Spec)
	}
}
