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

import (
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/managed"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// bkciGitProvider 访问蓝盾代码库的代码源：已登记到蓝盾的代码库不论是否启用 bkci_git 代码源都可访问
var bkciGitProvider = sourcectl.Provider{Spec: config.SourceProviderSpecBkCIGit}

// bkciBranchExists 对蓝盾的关键字搜索结果精确匹配，达到上限仍是满页时不能断言分支不存在。
func bkciBranchExists(ctx context.Context, controller sourcectl.RepoController, branch string) (bool, error) {
	const (
		pageSize = 100
		maxPages = 5
	)
	for page := int64(1); page <= maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return false, errors.Wrap(err, "branch search canceled")
		}
		refs, err := controller.ListRefs(ctx, sourcectl.RefsQuery{
			Kind: sourcectl.RefKindBranch, Search: branch, Page: page, PageSize: pageSize,
		})
		if err != nil {
			return false, errors.Wrapf(err, "list matching branches on page %d", page)
		}
		if lo.ContainsBy(refs, func(ref sourcectl.Ref) bool { return ref.Name == branch }) {
			return true, nil
		}
		if len(refs) < pageSize {
			return false, nil
		}
	}
	return false, errors.Errorf("branch search limit exceeded after %d pages", maxPages)
}

// registerManagedToBkCI 用账密代码库的凭证将其登记到蓝盾，updateCredential 为 true 时同时更新已有的蓝盾凭证
func registerManagedToBkCI(
	ctx context.Context, db *mongo.Database, repo *managed.Repository, updateCredential bool,
) (*bkci.Repository, error) {
	record, err := bkci.NewRepositoryManager(db, repo.WorkspaceID).Ensure(ctx, bkci.RepositorySpec{
		URL:   repo.URL,
		Alias: repo.Alias,
		Credential: &bkci.RepositoryCredential{
			Username: repo.Credential.Username, Password: repo.Credential.Password,
		},
		UpdateCredential: updateCredential,
	})
	if err != nil {
		return nil, errors.Wrapf(err, "register repository %s to bkci", repo.Alias)
	}
	return record, nil
}

// managedAliasOf 可能是账密代码库时返回其别名，否则返回空：
// 按别名查询时即为别名；按 Hash ID 查询时，蓝盾登记记录带凭证说明是从账密代码库同步的
func managedAliasOf(
	ctx context.Context, db *mongo.Database, workspaceID, repositoryID string, idType sourcectl.BkCIRepoIDType,
) (string, error) {
	if idType != sourcectl.BkCIRepoIDTypeID {
		return repositoryID, nil
	}
	record, err := store.Of(db, bkci.RepositoryMeta).
		Get(ctx, bkci.ByWorkspaceAndRepositoryID(workspaceID, repositoryID))
	switch {
	case errors.Is(err, bkci.ErrRepositoryNotFound):
		return "", nil
	case err != nil:
		return "", errors.Wrapf(err, "get workspace %s bkci repository %s", workspaceID, repositoryID)
	case record.CredentialID == "":
		return "", nil
	default:
		return record.Alias, nil
	}
}

// newBkCIRepoController 创建通过蓝盾接口访问代码库的 RepoController
func newBkCIRepoController(
	ctx context.Context, db *mongo.Database, workspaceID, repositoryID string, idType sourcectl.BkCIRepoIDType,
) (sourcectl.RepoController, error) {
	project, err := store.Of(db, bkci.ProjectMeta).Get(ctx, bkci.ByWorkspace(workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get bkci project by workspace %s", workspaceID)
	}
	controller, err := sourcectl.NewRepoController(ctx, sourcectl.Repo{
		Provider: bkciGitProvider,
		BkCI:     &sourcectl.BkCIRepoRef{ProjectCode: project.Code, ID: repositoryID, IDType: idType},
	})
	if err != nil {
		return nil, errors.Wrapf(err, "bkci repository %s", repositoryID)
	}
	return controller, nil
}
