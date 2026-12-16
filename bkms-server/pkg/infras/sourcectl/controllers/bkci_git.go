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

package controllers

import (
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// BkCIGitRepoController bkci_git 代码源的 RepoController，通过蓝盾接口访问已登记到蓝盾项目的代码库
type BkCIGitRepoController struct {
	ref sourcectl.BkCIRepoRef
}

// NewBkCIGitRepoController 创建 BkCIGitRepoController，须指定蓝盾项目与代码库
func NewBkCIGitRepoController(_ context.Context, repo sourcectl.Repo) (sourcectl.RepoController, error) {
	if repo.BkCI == nil || repo.BkCI.ProjectCode == "" || repo.BkCI.ID == "" {
		return nil, errors.Wrapf(sourcectl.ErrUnsupported, "bkci repository of %s is not specified", repo.URL)
	}
	return &BkCIGitRepoController{ref: *repo.BkCI}, nil
}

// Touch 通过列出分支校验能否访问
func (c *BkCIGitRepoController) Touch(ctx context.Context) error {
	if _, err := c.ListRefs(ctx, sourcectl.RefsQuery{Kind: sourcectl.RefKindBranch, Page: 1, PageSize: 1}); err != nil {
		return errors.Wrap(err, "touch bkci repository")
	}
	return nil
}

// ListRefs 通过蓝盾接口列出分支或 Tag，调用前须由入口完成空间鉴权
func (c *BkCIGitRepoController) ListRefs(ctx context.Context, query sourcectl.RefsQuery) ([]sourcectl.Ref, error) {
	client, err := bkci.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "create bkci client")
	}
	listFunc := client.ListRepositoryBranches
	if query.Kind == sourcectl.RefKindTag {
		listFunc = client.ListRepositoryTags
	}
	refs, err := listFunc(
		ctx, c.ref.ProjectCode, c.ref.ID, string(c.ref.IDType), query.Search, query.Page, query.PageSize,
	)
	if err != nil {
		return nil, errors.Wrapf(
			err, "list %s of bkci repository %s in project %s", query.Kind, c.ref.ID, c.ref.ProjectCode,
		)
	}
	return lo.Map(refs, func(ref bkci.RepositoryRef, _ int) sourcectl.Ref {
		return sourcectl.Ref{Name: ref.Name, Path: ref.Path, SHA: ref.SHA, LinkURL: ref.LinkURL}
	}), nil
}
