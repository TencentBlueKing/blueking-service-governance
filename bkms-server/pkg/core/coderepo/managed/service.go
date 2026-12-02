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

package managed

import (
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	// 注册各代码源的 RepoController
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/controllers"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// Spec 账密代码库的参数
type Spec struct {
	// WorkspaceID 工作空间 ID
	WorkspaceID string
	// Provider 代码源
	Provider sourcectl.Provider
	// URL 仓库地址
	URL string
	// Username 仓库账号，公开仓库为空
	Username string
	// Password 仓库密码，账号不变时为空则沿用已保存的
	Password string
}

// Draft 按参数生成尚未保存的代码库，同时返回已保存的同名代码库，不存在时为 nil。
// 别名由仓库地址生成，凭证规则见 mergeCredential
func Draft(ctx context.Context, db *mongo.Database, spec Spec) (target, existing *Repository, err error) {
	if err = sourcectl.ValidateURL(spec.Provider, spec.URL); err != nil {
		return nil, nil, errors.Wrapf(err, "validate url of repository %s", spec.URL)
	}
	alias, err := DeriveAlias(spec.Provider.Name, spec.URL)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "derive alias of repository %s", spec.URL)
	}

	existing, err = Get(ctx, db, spec.WorkspaceID, alias)
	switch {
	case errors.Is(err, ErrRepositoryNotFound):
		existing = nil
	case err != nil:
		return nil, nil, errors.Wrapf(err, "draft repository %s", alias)
	}

	var saved *Credential
	if existing != nil && existing.Provider == spec.Provider.Name {
		saved = existing.Credential
	}
	credential, err := mergeCredential(saved, spec.Username, spec.Password)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "repository %s", alias)
	}
	target = &Repository{
		WorkspaceID: spec.WorkspaceID,
		Alias:       alias,
		URL:         spec.URL,
		Provider:    spec.Provider.Name,
		Credential:  credential,
	}
	return target, existing, nil
}

// CredentialChanged 相比已保存的代码库，凭证是否有变化；existing 为 nil 表示尚未保存
func CredentialChanged(target, existing *Repository) bool {
	return existing == nil || lo.FromPtr(existing.Credential) != lo.FromPtr(target.Credential)
}

// Save 保存 Draft 生成的代码库：existing 为 nil 时创建，否则有变化时更新，不校验能否访问
func Save(ctx context.Context, db *mongo.Database, target, existing *Repository) (*Repository, error) {
	repos := store.Of(db, RepositoryMeta)
	if existing == nil {
		if user, err := auth.GetUser(ctx); err == nil {
			target.Creator = user.ID
		}
		if err := repos.Create(ctx, target); err != nil {
			return nil, errors.Wrapf(err, "create workspace %s repository %s", target.WorkspaceID, target.Alias)
		}
		return target, nil
	}

	if existing.URL == target.URL && existing.Provider == target.Provider && !CredentialChanged(target, existing) {
		return existing, nil
	}
	target.Creator, target.CreatedAt = existing.Creator, existing.CreatedAt
	if err := repos.Update(
		ctx, target, store.UpdateSelected("url", "provider", "basicAuth"),
		ByWorkspaceAndAlias(target.WorkspaceID, target.Alias),
	); err != nil {
		return nil, errors.Wrapf(err, "update workspace %s repository %s", target.WorkspaceID, target.Alias)
	}
	return target, nil
}

// Get 获取代码库
func Get(ctx context.Context, db *mongo.Database, workspaceID, alias string) (*Repository, error) {
	repo, err := store.Of(db, RepositoryMeta).Get(ctx, ByWorkspaceAndAlias(workspaceID, alias))
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace %s repository %s", workspaceID, alias)
	}
	return repo, nil
}

// NewRepoController 创建直接访问仓库的 RepoController，代码库可以尚未保存
func NewRepoController(ctx context.Context, repo *Repository) (sourcectl.RepoController, error) {
	provider, err := sourcectl.Resolve(repo.Provider)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve source provider of repository %s", repo.Alias)
	}
	var basicAuth *sourcectl.BasicAuth
	if repo.Credential != nil {
		basicAuth = &sourcectl.BasicAuth{Username: repo.Credential.Username, Password: repo.Credential.Password}
	}
	controller, err := sourcectl.NewRepoController(ctx, sourcectl.Repo{
		Provider: provider, URL: repo.URL, Auth: basicAuth,
	})
	if err != nil {
		return nil, errors.Wrapf(err, "repository %s", repo.Alias)
	}
	return controller, nil
}
