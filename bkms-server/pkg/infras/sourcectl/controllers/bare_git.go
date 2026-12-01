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

// Package controllers 各代码源的 RepoController 实现，按 spec 在 init 中注册
package controllers

import (
	"context"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/git"
)

func init() {
	sourcectl.RegisterRepoController(config.SourceProviderSpecBareGit, NewBareGitRepoController)
}

// BareGitRepoController bare_git 代码源的 RepoController，通过 Git 协议访问，账号密码可选
type BareGitRepoController struct {
	client *git.Client
}

// NewBareGitRepoController 创建 BareGitRepoController，未提供账号密码时匿名访问
func NewBareGitRepoController(_ context.Context, repo sourcectl.Repo) (sourcectl.RepoController, error) {
	var cred git.Credential
	if repo.Auth != nil {
		cred = git.Credential{Username: repo.Auth.Username, Password: repo.Auth.Password}
	}
	client, err := git.NewClient(repo.URL, cred)
	if err != nil {
		return nil, convertGitErr(err, repo.URL)
	}
	return &BareGitRepoController{client: client}, nil
}

// Touch 校验能否访问
func (c *BareGitRepoController) Touch(ctx context.Context) error {
	return convertGitErr(c.client.Touch(ctx), c.client.URL)
}

// ListRefs 列出分支或 Tag，过滤后分页
func (c *BareGitRepoController) ListRefs(ctx context.Context, query sourcectl.RefsQuery) ([]sourcectl.Ref, error) {
	refs, err := c.client.ListRefs(ctx)
	if err != nil {
		return nil, convertGitErr(err, c.client.URL)
	}

	var items []git.Ref
	if query.Kind == sourcectl.RefKindTag {
		items = refs.Tags
		sortTagsDesc(items)
	} else {
		items = refs.Branches
		sortBranches(items, refs.DefaultBranch)
	}
	if search := strings.ToLower(strings.TrimSpace(query.Search)); search != "" {
		items = lo.Filter(items, func(ref git.Ref, _ int) bool {
			return strings.Contains(strings.ToLower(ref.Name), search)
		})
	}

	if query.Page < 1 || query.PageSize < 1 {
		return []sourcectl.Ref{}, nil
	}
	page := lo.Subset(items, int((query.Page-1)*query.PageSize), uint(query.PageSize))
	return lo.Map(page, func(ref git.Ref, _ int) sourcectl.Ref {
		return sourcectl.Ref{Name: ref.Name, Path: ref.Path, SHA: ref.SHA}
	}), nil
}

// convertGitErr 转为代码源错误
func convertGitErr(err error, repoURL string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, git.ErrInvalidRepoURL):
		return errors.Wrapf(sourcectl.ErrInvalidURL, "%v", err)
	case errors.Is(err, git.ErrAuthFailed):
		return errors.Wrapf(sourcectl.ErrAuthFailed, "access repository %s: %v", repoURL, err)
	default:
		return errors.Wrapf(sourcectl.ErrUnreachable, "access repository %s: %v", repoURL, err)
	}
}

// sortBranches 默认分支在前，其余按名称
func sortBranches(branches []git.Ref, defaultBranch string) {
	slices.SortStableFunc(branches, func(a, b git.Ref) int {
		switch {
		case a.Name == defaultBranch && b.Name != defaultBranch:
			return -1
		case b.Name == defaultBranch && a.Name != defaultBranch:
			return 1
		default:
			return strings.Compare(a.Name, b.Name)
		}
	})
}

// sortTagsDesc semver Tag 从新到旧在前，其余按名称倒序
func sortTagsDesc(tags []git.Ref) {
	slices.SortStableFunc(tags, func(a, b git.Ref) int {
		va, errA := semver.NewVersion(a.Name)
		vb, errB := semver.NewVersion(b.Name)
		switch {
		case errA == nil && errB == nil:
			return vb.Compare(va)
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			return strings.Compare(b.Name, a.Name)
		}
	})
}
