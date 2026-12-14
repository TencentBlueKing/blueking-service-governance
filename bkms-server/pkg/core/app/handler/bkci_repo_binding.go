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

package handler

import (
	"github.com/pkg/errors"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	coderepoapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// collectRepositoriesForCreateApp 创建应用时要保存的代码库
func collectRepositoriesForCreateApp(
	workspaceID string,
	appType string,
	helmSpec *bkmsapp.HelmSpec,
	buildConfig *build.AppBuildConfig,
) []coderepo.SaveSpec {
	var repos []coderepo.SaveSpec

	if buildConfig != nil && buildConfig.SourceType == build.SourceTypeCodeRepository && buildConfig.CodeRepo != nil {
		repos = append(repos, coderepo.SaveSpec{
			WorkspaceID: workspaceID,
			Provider:    string(buildConfig.CodeRepo.Type),
			URL:         buildConfig.CodeRepo.RepoURL,
			Alias:       buildConfig.CodeRepo.RepoAlias,
			Username:    buildConfig.CodeRepo.Username,
			Password:    buildConfig.CodeRepo.Password,
		})
	}

	if appruntime.IsHelmBasedType(appType) && helmSpec != nil {
		repos = append(repos, helmSourceRepositoriesToSave(workspaceID, helmSpec.HelmSource)...)
	}

	return repos
}

// helmSourceRepositoriesToSave Helm Git 来源要保存的代码库
func helmSourceRepositoriesToSave(workspaceID string, helmSource *bkmsapp.HelmSource) []coderepo.SaveSpec {
	if helmSource == nil ||
		helmSource.RepoType != bkmsapp.HelmSourceRepoTypeGit ||
		helmSource.GitRepoConfig == nil {
		return nil
	}
	return []coderepo.SaveSpec{{
		WorkspaceID: workspaceID,
		Provider:    string(helmSource.GitRepoConfig.Type),
		URL:         helmSource.GitRepoConfig.RepoURL,
		Alias:       helmSource.GitRepoConfig.RepoAlias,
		Username:    helmSource.GitRepoConfig.Username,
		Password:    helmSource.GitRepoConfig.Password,
	}}
}

// resolveHelmGitRepo 确定 Helm Git 来源的代码源与别名
func resolveHelmGitRepo(helmSource *bkmsapp.HelmSource) error {
	if helmSource == nil || helmSource.RepoType != bkmsapp.HelmSourceRepoTypeGit || helmSource.GitRepoConfig == nil {
		return nil
	}
	gitRepo := helmSource.GitRepoConfig
	provider, err := sourcectl.Resolve(string(gitRepo.Type))
	if err != nil {
		return bkerrs.Match(errors.Wrap(err, "resolve source provider of helm git repository"), coderepoapierrs.Rules)
	}
	alias, err := coderepo.ResolveAlias(provider, gitRepo.RepoURL, gitRepo.RepoAlias)
	if err != nil {
		return bkerrs.Match(errors.Wrap(err, "resolve alias of helm git repository"), coderepoapierrs.Rules)
	}
	gitRepo.Type, gitRepo.RepoAlias = bkmsapp.GitRepoType(provider.Name), alias
	return nil
}
