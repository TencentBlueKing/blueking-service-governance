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
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/managed"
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
	// Alias 别名，仅蓝盾代码库使用，账密代码库由仓库地址生成
	Alias string
	// Username 仓库账号，仅账密代码库使用
	Username string
	// Password 仓库密码，仅账密代码库使用，账号不变时为空则沿用已保存的
	Password string
}

// RepoRef 构建配置引用的代码库
type RepoRef struct {
	// WorkspaceID 工作空间 ID
	WorkspaceID string
	// Provider 代码源名称，为空或历史取值时取默认代码源
	Provider string
	// URL 仓库地址
	URL string
	// Alias 代码库别名
	Alias string
}

// SaveAll 按代码库类别保存代码库，跳过地址为空的与重复的，见 Save
func SaveAll(ctx context.Context, db *mongo.Database, specs []SaveSpec) error {
	specs = lo.Uniq(lo.Filter(specs, func(spec SaveSpec, _ int) bool { return spec.URL != "" }))
	for _, spec := range specs {
		if err := Save(ctx, db, spec); err != nil {
			return errors.Wrapf(err, "save repository %s", spec.URL)
		}
	}
	return nil
}

// Save 按代码库类别保存代码库，不校验能否访问：
//   - 账密代码库：保存到 code_repositories；有凭证时先同步登记到蓝盾，凭证有变化时更新蓝盾凭证
//   - 蓝盾代码库：以 OAuth 登记到蓝盾，只保存到 bkci_repositories
//
// 涉及 code_repositories、bkci_repositories、bkci_projects
func Save(ctx context.Context, db *mongo.Database, spec SaveSpec) error {
	provider, kind, err := resolveProvider(spec.Provider)
	if err != nil {
		return errors.Wrapf(err, "save repository %s", spec.URL)
	}
	switch kind {
	case KindManaged:
		return saveManaged(ctx, db, provider, spec)
	case KindBkCI:
		_, err = saveBkCI(ctx, db, provider, spec)
		return err
	default:
		return errors.Wrapf(sourcectl.ErrUnsupported, "save %s repository", kind)
	}
}

// EnsureBkCIRepository 构建前确保代码库已登记到蓝盾，返回蓝盾侧的登记记录：
//   - 账密代码库：须已保存且有凭证，否则返回 ErrRepositoryCredentialRequired
//   - 蓝盾代码库：未登记时以 OAuth 登记（兼容历史数据）
//
// 涉及 code_repositories、bkci_repositories、bkci_projects
func EnsureBkCIRepository(ctx context.Context, db *mongo.Database, ref RepoRef) (*bkci.Repository, error) {
	_, kind, err := resolveProvider(ref.Provider)
	if err != nil {
		return nil, errors.Wrapf(err, "ensure bkci repository %s", ref.Alias)
	}
	switch kind {
	case KindManaged:
		repo, err := managed.Get(ctx, db, ref.WorkspaceID, ref.Alias)
		if err != nil {
			return nil, errors.Wrap(err, "get basic auth repository to build")
		}
		if repo.Credential == nil {
			return nil, errors.Wrapf(ErrRepositoryCredentialRequired, "repository %s", repo.Alias)
		}
		return registerManagedToBkCI(ctx, db, repo, false)
	case KindBkCI:
		record, err := bkci.NewRepositoryManager(db, ref.WorkspaceID).Initialize(ctx, ref.URL, ref.Alias)
		if err != nil {
			return nil, errors.Wrapf(err, "register repository %s to bkci", ref.Alias)
		}
		return record, nil
	default:
		return nil, errors.Wrapf(sourcectl.ErrUnsupported, "build %s repository with bkci", kind)
	}
}

// DraftRepoController 按尚未保存的代码库配置创建 RepoController，只支持账密代码库
func DraftRepoController(
	ctx context.Context, db *mongo.Database, spec SaveSpec,
) (sourcectl.RepoController, error) {
	provider, kind, err := resolveProvider(spec.Provider)
	if err != nil {
		return nil, errors.Wrapf(err, "access unsaved repository %s", spec.URL)
	}
	if kind != KindManaged {
		return nil, errors.Wrapf(sourcectl.ErrUnsupported, "access unsaved %s repository", kind)
	}
	return draftManagedController(ctx, db, provider, spec)
}

func draftManagedController(
	ctx context.Context, db *mongo.Database, provider sourcectl.Provider, spec SaveSpec,
) (sourcectl.RepoController, error) {
	target, _, err := managed.Draft(ctx, db, toManagedSpec(provider, spec))
	if err != nil {
		return nil, errors.Wrapf(err, "draft repository %s", spec.URL)
	}
	controller, err := managed.NewRepoController(ctx, target)
	if err != nil {
		return nil, errors.Wrapf(err, "access unsaved repository %s", spec.URL)
	}
	return controller, nil
}

// CheckBranches 检查目标仓库的分支。OAuth 仓库即使没有待检查分支也先登记，账密仓库不保存。
func CheckBranches(
	ctx context.Context, db *mongo.Database, spec SaveSpec, branches []string,
) (map[string]bool, error) {
	provider, kind, err := resolveProvider(spec.Provider)
	if err != nil {
		return nil, errors.Wrap(err, "resolve target repository provider")
	}
	if kind == KindManaged {
		controller, draftErr := draftManagedController(ctx, db, provider, spec)
		if draftErr != nil {
			return nil, errors.Wrap(draftErr, "prepare target repository")
		}
		// bare_git 在本地分页，一次拉取全部分支，避免每个分支重复访问远端。
		refs, listErr := controller.ListRefs(ctx, sourcectl.RefsQuery{
			Kind: sourcectl.RefKindBranch, Page: 1, PageSize: math.MaxInt32,
		})
		if listErr != nil {
			return nil, errors.Wrap(listErr, "list target repository branches")
		}
		return lo.SliceToMap(refs, func(ref sourcectl.Ref) (string, bool) { return ref.Name, true }), nil
	}
	if kind != KindBkCI {
		return nil, errors.Wrapf(sourcectl.ErrUnsupported, "check branches of %s repository", kind)
	}
	record, err := saveBkCI(ctx, db, provider, spec)
	if err != nil {
		return nil, errors.Wrap(err, "prepare target bkci repository")
	}
	controller, err := sourcectl.NewRepoController(ctx, sourcectl.Repo{
		Provider: provider,
		BkCI: &sourcectl.BkCIRepoRef{
			ProjectCode: record.ProjectCode, ID: record.ID, IDType: sourcectl.BkCIRepoIDTypeID,
		},
	})
	if err != nil {
		return nil, errors.Wrapf(err, "access bkci repository %s", record.ID)
	}
	found := make(map[string]bool)
	for _, branch := range lo.Uniq(branches) {
		if branch == "" {
			continue
		}
		// 蓝盾按关键字搜索，须逐页精确匹配，不能把相似分支当成命中。
		query := sourcectl.RefsQuery{Kind: sourcectl.RefKindBranch, Search: branch, Page: 1, PageSize: 100}
		for ; ; query.Page++ {
			refs, listErr := controller.ListRefs(ctx, query)
			if listErr != nil {
				return nil, errors.Wrapf(listErr, "check branch %s of repository %s", branch, record.ID)
			}
			found[branch] = lo.ContainsBy(refs, func(ref sourcectl.Ref) bool { return ref.Name == branch })
			if found[branch] || len(refs) < int(query.PageSize) {
				break
			}
		}
	}
	return found, nil
}

// ListRefs 列出工作空间已保存代码库的分支或 Tag，代码库由蓝盾代码库 Hash ID 或别名指定：
//   - 账密代码库（按别名，或按同步到蓝盾后的 Hash ID）：用 bkms 保存的凭证直接访问仓库
//   - 其余：通过蓝盾接口访问
//
// 涉及 code_repositories、bkci_repositories、bkci_projects
func ListRefs(
	ctx context.Context,
	db *mongo.Database,
	workspaceID, repositoryID string,
	idType sourcectl.BkCIRepoIDType,
	query sourcectl.RefsQuery,
) ([]sourcectl.Ref, error) {
	controller, err := lookupRepoController(ctx, db, workspaceID, repositoryID, idType)
	if err != nil {
		return nil, errors.Wrapf(err, "list %s of repository %s", query.Kind, repositoryID)
	}
	refs, err := controller.ListRefs(ctx, query)
	if err != nil {
		return nil, errors.Wrapf(err, "list %s of repository %s", query.Kind, repositoryID)
	}
	return refs, nil
}

// lookupRepoController 按蓝盾代码库 Hash ID 或别名找到代码库，创建对应的 RepoController
func lookupRepoController(
	ctx context.Context, db *mongo.Database, workspaceID, repositoryID string, idType sourcectl.BkCIRepoIDType,
) (sourcectl.RepoController, error) {
	alias, err := managedAliasOf(ctx, db, workspaceID, repositoryID, idType)
	if err != nil {
		return nil, errors.Wrapf(err, "lookup repository %s", repositoryID)
	}
	if alias != "" {
		repo, err := managed.Get(ctx, db, workspaceID, alias)
		switch {
		case err == nil:
			// 历史数据可能把蓝盾代码库保存在 code_repositories 中，这类代码库仍按蓝盾接口访问
			if KindOfStoredProvider(repo.Provider) == KindManaged {
				return managed.NewRepoController(ctx, repo)
			}
		case !errors.Is(err, managed.ErrRepositoryNotFound):
			return nil, errors.Wrapf(err, "lookup repository %s", repositoryID)
		}
	}
	return newBkCIRepoController(ctx, db, workspaceID, repositoryID, idType)
}

// saveManaged 保存账密代码库：有凭证时先同步登记到蓝盾，成功后再保存，同步失败时不改动已保存的代码库
func saveManaged(ctx context.Context, db *mongo.Database, provider sourcectl.Provider, spec SaveSpec) error {
	target, existing, err := managed.Draft(ctx, db, toManagedSpec(provider, spec))
	if err != nil {
		return errors.Wrapf(err, "draft repository %s", spec.URL)
	}
	if target.Credential != nil {
		if _, err = registerManagedToBkCI(ctx, db, target, managed.CredentialChanged(target, existing)); err != nil {
			return errors.Wrapf(err, "sync repository %s to bkci", target.Alias)
		}
	}
	if _, err = managed.Save(ctx, db, target, existing); err != nil {
		return errors.Wrapf(err, "save repository %s", target.Alias)
	}
	return nil
}

// saveBkCI 以 OAuth 登记蓝盾代码库，已登记时跳过
func saveBkCI(
	ctx context.Context, db *mongo.Database, provider sourcectl.Provider, spec SaveSpec,
) (*bkci.Repository, error) {
	if err := sourcectl.ValidateURL(provider, spec.URL); err != nil {
		return nil, errors.Wrapf(err, "validate url of repository %s", spec.URL)
	}
	if spec.Alias == "" {
		return nil, errors.Wrapf(ErrAliasRequired, "repository %s", spec.URL)
	}
	record, err := bkci.NewRepositoryManager(db, spec.WorkspaceID).Initialize(ctx, spec.URL, spec.Alias)
	if err != nil {
		return nil, errors.Wrapf(err, "register repository %s to bkci", spec.Alias)
	}
	return record, nil
}

func toManagedSpec(provider sourcectl.Provider, spec SaveSpec) managed.Spec {
	return managed.Spec{
		WorkspaceID: spec.WorkspaceID,
		Provider:    provider,
		URL:         spec.URL,
		Username:    spec.Username,
		Password:    spec.Password,
	}
}

// ListSpec 列出代码库的参数
type ListSpec struct {
	// WorkspaceID 工作空间 ID
	WorkspaceID string
	// Keyword 别名或地址关键字，忽略大小写
	Keyword string
	// Page 页码，从 1 开始
	Page int64
	// PageSize 每页数量
	PageSize int64
}

// ListedRepository 列表中的代码库：同一别名在 bkms 与蓝盾各有一份记录时合并为一项
type ListedRepository struct {
	// Kind 代码库类别
	Kind Kind
	// Alias 别名
	Alias string
	// URL 仓库地址
	URL string
	// Provider 代码源名称
	Provider string
	// HasCredential 是否配置了仓库账号密码
	HasCredential bool
	// Username 仓库账号，密码不返回
	Username string
	// BkCIID 蓝盾代码库 Hash ID，未登记到蓝盾时为空
	BkCIID string
	// BkCIType 蓝盾代码库类型，未登记到蓝盾时为空
	BkCIType string
	// Creator 创建人
	Creator string
	// CreatedAt 创建时间
	CreatedAt time.Time
	// UpdatedAt 更新时间
	UpdatedAt time.Time
}

// ListResult 代码库列表
type ListResult struct {
	// Total 过滤后的总条数
	Total int
	// Items 当前页的代码库
	Items []*ListedRepository
}

// List 列出工作空间已登记的代码库：以 code_repositories 为准，
// 合并其在 bkci_repositories 中的登记信息；只在蓝盾登记的代码库不单独列出，需要时用蓝盾 OAuth 项目接口查询。
//
// 涉及 code_repositories、bkci_repositories
func List(ctx context.Context, db *mongo.Database, spec ListSpec) (*ListResult, error) {
	managedRepos, err := store.Of(db, managed.RepositoryMeta).List(ctx, managed.ByWorkspace(spec.WorkspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace %s managed repositories", spec.WorkspaceID)
	}
	bkciRepos, err := store.Of(db, bkci.RepositoryMeta).List(ctx, bkci.ByWorkspace(spec.WorkspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace %s bkci repositories", spec.WorkspaceID)
	}

	items := mergeRepositories(managedRepos, bkciRepos)
	items = filterRepositories(items, spec)
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].UpdatedAt.Equal(items[j].UpdatedAt) {
			return items[i].UpdatedAt.After(items[j].UpdatedAt)
		}
		return items[i].Alias < items[j].Alias
	})
	return &ListResult{Total: len(items), Items: pageRepositories(items, spec.Page, spec.PageSize)}, nil
}

// mergeRepositories 以账密代码库为主线合并蓝盾登记信息，只在蓝盾登记的代码库不计入列表
func mergeRepositories(managedRepos []managed.Repository, bkciRepos []bkci.Repository) []*ListedRepository {
	items := make([]*ListedRepository, 0, len(managedRepos))
	byAlias := make(map[string]*ListedRepository, len(managedRepos))

	for i := range managedRepos {
		repo := &managedRepos[i]
		item := &ListedRepository{
			Kind:      KindOfStoredProvider(repo.Provider),
			Alias:     repo.Alias,
			URL:       repo.URL,
			Provider:  repo.Provider,
			Creator:   repo.Creator,
			CreatedAt: repo.CreatedAt,
			UpdatedAt: repo.UpdatedAt,
		}
		// 历史数据里可能存在以蓝盾代码源保存、但没有凭证的记录，不能当成账密代码库
		if item.Kind == KindManaged && repo.Credential != nil {
			item.HasCredential = true
			item.Username = repo.Credential.Username
		}
		items = append(items, item)
		byAlias[repo.Alias] = item
	}

	for i := range bkciRepos {
		repo := &bkciRepos[i]
		if item, ok := byAlias[repo.Alias]; ok {
			item.BkCIID, item.BkCIType = repo.ID, repo.Type
		}
	}
	return items
}

// filterRepositories 按关键字过滤别名与地址
func filterRepositories(items []*ListedRepository, spec ListSpec) []*ListedRepository {
	keyword := strings.ToLower(strings.TrimSpace(spec.Keyword))
	if keyword == "" {
		return items
	}
	return lo.Filter(items, func(item *ListedRepository, _ int) bool {
		return strings.Contains(strings.ToLower(item.Alias), keyword) ||
			strings.Contains(strings.ToLower(item.URL), keyword)
	})
}

// pageRepositories 按页码取一页
func pageRepositories(items []*ListedRepository, page, pageSize int64) []*ListedRepository {
	if page < 1 || pageSize < 1 {
		return []*ListedRepository{}
	}
	return lo.Subset(items, int((page-1)*pageSize), uint(pageSize))
}

// KindOfStoredProvider 已保存的代码源名称对应的代码库类别，无法识别时按账密代码库处理
func KindOfStoredProvider(name string) Kind {
	if provider, ok := lo.Find(config.G.SourceProviders, func(p config.SourceProviderConfig) bool {
		return p.Name == name
	}); ok {
		if kind, err := KindOf(provider); err == nil {
			return kind
		}
	}
	// 历史取值按蓝盾代码库处理
	if name == config.LegacySourceProviderName || name == sourcectl.LegacyTypeGitHub {
		return KindBkCI
	}
	return KindManaged
}
