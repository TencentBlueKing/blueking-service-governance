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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	// 注册各代码源的 RepoController
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/controllers"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// SaveSpec 保存代码库的参数
type SaveSpec struct {
	// WorkspaceID 工作空间 ID
	WorkspaceID string
	// Provider 代码源名称，为空或历史取值时取默认代码源
	Provider string
	// URL 仓库地址
	URL string
	// Alias 别名，仅bkci_git 方式使用
	Alias string
	// Username 仓库账号，仅 bare_git 方式使用
	Username string
	// Password 仓库密码，仅 bare_git 方式使用，账号不变时为空则沿用已保存的
	Password string
}

// Draft 按参数生成尚未保存的代码库，凭证规则见 mergeBasicAuth
func Draft(ctx context.Context, db *mongo.Database, spec SaveSpec) (*CodeRepository, error) {
	target, _, err := draft(ctx, db, spec)
	return target, err
}

// Save 创建或更新代码库，不校验能否访问
func Save(ctx context.Context, db *mongo.Database, spec SaveSpec) (*CodeRepository, error) {
	target, existing, err := draft(ctx, db, spec)
	if err != nil {
		return nil, err
	}

	repos := store.Of(db, CodeRepositoryMeta)
	if existing == nil {
		if user, userErr := auth.GetUser(ctx); userErr == nil {
			target.Creator = user.ID
		}
		if err = repos.Create(ctx, target); err != nil {
			return nil, errors.Wrapf(err, "create workspace %s repository %s", spec.WorkspaceID, target.Alias)
		}
		return target, nil
	}

	if existing.URL == target.URL && existing.Provider == target.Provider &&
		lo.FromPtr(existing.BasicAuth) == lo.FromPtr(target.BasicAuth) {
		return existing, nil
	}
	target.Creator, target.CreatedAt = existing.Creator, existing.CreatedAt
	if err = repos.Update(
		ctx, target, store.UpdateSelected("url", "provider", "basicAuth"),
		ByWorkspaceAndAlias(spec.WorkspaceID, target.Alias),
	); err != nil {
		return nil, errors.Wrapf(err, "update workspace %s repository %s", spec.WorkspaceID, target.Alias)
	}
	return target, nil
}

// Get 获取代码库
func Get(ctx context.Context, db *mongo.Database, workspaceID, alias string) (*CodeRepository, error) {
	repo, err := store.Of(db, CodeRepositoryMeta).Get(ctx, ByWorkspaceAndAlias(workspaceID, alias))
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace %s repository %s", workspaceID, alias)
	}
	return repo, nil
}

// NewRepoController 创建访问代码库的 RepoController，代码库可以尚未保存
func NewRepoController(ctx context.Context, repo *CodeRepository) (sourcectl.RepoController, error) {
	provider, err := sourcectl.Resolve(repo.Provider)
	if err != nil {
		return nil, err
	}
	var basicAuth *sourcectl.BasicAuth
	if repo.BasicAuth != nil {
		basicAuth = &sourcectl.BasicAuth{Username: repo.BasicAuth.Username, Password: repo.BasicAuth.Password}
	}
	return sourcectl.NewRepoController(ctx, sourcectl.Repo{Provider: provider, URL: repo.URL, Auth: basicAuth})
}

// draft 生成尚未保存的代码库，同时返回已保存的同名代码库，不存在时为 nil
func draft(ctx context.Context, db *mongo.Database, spec SaveSpec) (target, existing *CodeRepository, err error) {
	provider, err := sourcectl.Resolve(spec.Provider)
	if err != nil {
		return nil, nil, err
	}
	if err = sourcectl.ValidateURL(provider, spec.URL); err != nil {
		return nil, nil, err
	}
	alias, err := ResolveAlias(provider, spec.URL, spec.Alias)
	if err != nil {
		return nil, nil, err
	}

	existing, err = store.Of(db, CodeRepositoryMeta).Get(ctx, ByWorkspaceAndAlias(spec.WorkspaceID, alias))
	switch {
	case errors.Is(err, ErrRepositoryNotFound):
		existing = nil
	case err != nil:
		return nil, nil, errors.Wrapf(err, "get workspace %s repository %s", spec.WorkspaceID, alias)
	}

	target = &CodeRepository{WorkspaceID: spec.WorkspaceID, Alias: alias, URL: spec.URL, Provider: provider.Name}
	if provider.Spec == config.SourceProviderSpecBareGit {
		var saved *BasicAuth
		if existing != nil && existing.Provider == provider.Name {
			saved = existing.BasicAuth
		}
		if target.BasicAuth, err = mergeBasicAuth(saved, spec.Username, spec.Password); err != nil {
			return nil, nil, errors.Wrapf(err, "repository %s", alias)
		}
	}
	return target, existing, nil
}
