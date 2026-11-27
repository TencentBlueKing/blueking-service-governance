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

package testutil

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
)

// BareGitSourceProviderName 单测使用的 bare_git 代码源名称
const BareGitSourceProviderName = "Git"

// BkCIGitSourceProvider 蓝盾 Git 代码源，名称沿用历史取值 TGit
func BkCIGitSourceProvider() config.SourceProviderConfig {
	return config.SourceProviderConfig{
		Name:    config.LegacySourceProviderName,
		Spec:    config.SourceProviderSpecBkCIGit,
		Label:   config.LegacySourceProviderName,
		Enabled: true,
	}
}

// BareGitSourceProvider 单测使用的 bare_git 代码源
func BareGitSourceProvider() config.SourceProviderConfig {
	return config.SourceProviderConfig{
		Name:    BareGitSourceProviderName,
		Spec:    config.SourceProviderSpecBareGit,
		Label:   BareGitSourceProviderName,
		Enabled: true,
	}
}

// UseSourceProviders 在当前测试内替换代码源配置
func UseSourceProviders(t CleanupTB, providers ...config.SourceProviderConfig) {
	t.Helper()
	prev := config.G
	var cfg config.Config
	if prev != nil {
		cfg = *prev
	}
	cfg.SourceProviders = providers
	config.G = &cfg
	t.Cleanup(func() { config.G = prev })
}
