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

package bkci

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	repoCredentialIDPrefix = "bkms_repo_" // #nosec G101
	repoCredentialIDMaxLen = buildTriggerCredentialIDMaxLen
	repoCredentialDescFmt  = "bkms repository credential for %s" // #nosec G101
)

// RepositoryCredential 代码库账号密码
type RepositoryCredential struct {
	Username string
	Password string
}

// RepositorySpec 登记代码库的参数
type RepositorySpec struct {
	// URL 代码库地址
	URL string
	// Alias 代码库别名
	Alias string
	// Credential 为空时以 OAuth 关联；否则用账号密码创建蓝盾凭证，以凭证关联
	Credential *RepositoryCredential
	// UpdateCredential 代码库已登记时是否用 Credential 更新蓝盾凭证
	UpdateCredential bool
}

// credentialID 以凭证关联时的蓝盾凭证 ID，OAuth 关联时为空
func (s RepositorySpec) credentialID() string {
	if s.Credential == nil {
		return ""
	}
	return repositoryCredentialID(s.Alias)
}

// repoType 登记到蓝盾的代码库类型
func (s RepositorySpec) repoType() string {
	return lo.Ternary(s.Credential == nil, bkci.RepoTypeCodeGit, bkci.RepoTypeCodeTGit)
}

// RepositoryManager 登记代码库到工作空间的蓝盾项目，登记记录保存在 bkci_repositories
type RepositoryManager struct {
	db          *mongo.Database
	workspaceID string
}

// NewRepositoryManager ...
func NewRepositoryManager(db *mongo.Database, workspaceID string) *RepositoryManager {
	return &RepositoryManager{db: db, workspaceID: workspaceID}
}

// Initialize 以 OAuth 登记代码库，已登记时跳过
func (m *RepositoryManager) Initialize(ctx context.Context, url, alias string) (*Repository, error) {
	return m.Ensure(ctx, RepositorySpec{URL: url, Alias: alias})
}

// Ensure 代码库未登记时登记到蓝盾，已登记时按需更新蓝盾凭证；不更新已登记代码库的地址。
// 已登记代码库的关联方式（OAuth / 凭证）须与参数一致
func (m *RepositoryManager) Ensure(ctx context.Context, spec RepositorySpec) (*Repository, error) {
	existing, err := store.Of(m.db, RepositoryMeta).Get(ctx, ByWorkspaceAndAlias(m.workspaceID, spec.Alias))
	switch {
	case errors.Is(err, ErrRepositoryNotFound):
		return m.create(ctx, spec)
	case err != nil:
		return nil, errors.Wrapf(err, "get workspace %s bkci repository %s", m.workspaceID, spec.Alias)
	}

	if credentialID := spec.credentialID(); existing.CredentialID != credentialID {
		return nil, errors.Errorf("bkci repository %s is bound with credential %q, expect %q",
			spec.Alias, existing.CredentialID, credentialID)
	}
	if existing.ID == "" || existing.Type == "" {
		if err = m.backfill(ctx, existing); err != nil {
			return nil, errors.Wrapf(err, "backfill bkci repository %s", spec.Alias)
		}
	}
	if spec.Credential == nil || !spec.UpdateCredential {
		return existing, nil
	}
	client, err := newBkCIClient(ctx)
	if err != nil {
		return nil, errors.Wrapf(err, "update credential of bkci repository %s", spec.Alias)
	}
	if err = saveCredential(ctx, client, existing.ProjectCode, existing.CredentialID, spec); err != nil {
		return nil, errors.Wrapf(err, "update credential of bkci repository %s", spec.Alias)
	}
	return existing, nil
}

// backfill 蓝盾登记信息缺失（id / type 为空）时按别名回查蓝盾列表，回填 hash id 与类型
func (m *RepositoryManager) backfill(ctx context.Context, repo *Repository) error {
	client, err := newBkCIClient(ctx)
	if err != nil {
		return errors.Wrap(err, "create bkci client")
	}
	_, repositories, err := client.ListRepository(
		ctx, repo.ProjectCode, "", bkci.PageForAllItems, bkci.PageSizeForAllItems,
	)
	if err != nil {
		return errors.Wrapf(err, "list bkci repositories for project %s", repo.ProjectCode)
	}
	// 蓝盾别名忽略大小写
	found, ok := lo.Find(repositories, func(r bkci.Repository) bool {
		return strings.EqualFold(r.Alias, repo.Alias)
	})
	if !ok {
		return errors.Errorf("repository with alias %s not found in bkci project %s", repo.Alias, repo.ProjectCode)
	}
	if found.ID == "" {
		return errors.Errorf("bkci repository %s returned empty hash id", repo.Alias)
	}
	fixed := *repo
	fixed.ID = found.ID
	if found.Type != "" {
		fixed.Type = found.Type
	}
	if err = store.Of(m.db, RepositoryMeta).Update(
		ctx, &fixed, store.UpdateSelected("id", "type"),
		ByWorkspaceAndAlias(repo.WorkspaceID, repo.Alias),
	); err != nil {
		return errors.Wrapf(err, "update bkci repository %s", repo.Alias)
	}
	*repo = fixed
	return nil
}

// create 登记代码库到蓝盾并保存记录
func (m *RepositoryManager) create(ctx context.Context, spec RepositorySpec) (*Repository, error) {
	project, err := store.Of(m.db, ProjectMeta).Get(ctx, ByWorkspace(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get project by workspace %s", m.workspaceID)
	}
	client, err := newBkCIClient(ctx)
	if err != nil {
		return nil, errors.Wrapf(err, "register repository %s to bkci", spec.Alias)
	}
	credentialID := spec.credentialID()
	if credentialID != "" {
		if err = saveCredential(ctx, client, project.Code, credentialID, spec); err != nil {
			return nil, errors.Wrapf(err, "save credential of repository %s", spec.Alias)
		}
	}
	bkciRepo, err := createOrReuse(ctx, client, project.Code, bkci.CreateRepositoryOptions{
		RepoType: spec.repoType(), URL: spec.URL, Alias: spec.Alias, CredentialID: credentialID,
	})
	if err != nil {
		return nil, errors.Wrapf(err, "register repository %s to bkci project %s", spec.Alias, project.Code)
	}
	// 蓝盾返回的 hash id 为空时拒绝落库：bkci_repositories 对 (id, projectCode) 建唯一索引，
	// 空 id 记录会阻塞同项目后续代码库登记（E11000 duplicate key），宁可在登记时失败重试
	if bkciRepo.ID == "" {
		return nil, errors.Errorf("bkci repository %s returned empty hash id", spec.Alias)
	}
	record := &Repository{
		ID:           bkciRepo.ID,
		Alias:        spec.Alias,
		URL:          bkciRepo.Url,
		Type:         bkciRepo.Type,
		WorkspaceID:  m.workspaceID,
		ProjectCode:  project.Code,
		CredentialID: credentialID,
		Creator:      auth.MustGetUser(ctx).ID,
	}
	if err = store.Of(m.db, RepositoryMeta).Create(ctx, record); err != nil {
		return nil, errors.Wrapf(err, "insert bkci repository %s to db", spec.Alias)
	}
	return record, nil
}

// newBkCIClient 以当前用户创建蓝盾客户端
func newBkCIClient(ctx context.Context) (bkci.Client, error) {
	client, err := bkci.New(auth.MustGetUser(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "create bkci client")
	}
	return client, nil
}

// createOrReuse 创建蓝盾代码库并返回其详情，别名已存在时复用已有的代码库
func createOrReuse(
	ctx context.Context, client bkci.Client, projectCode string, opts bkci.CreateRepositoryOptions,
) (*bkci.Repository, error) {
	hashID, err := client.CreateRepository(ctx, projectCode, opts)
	switch {
	case err == nil:
		repo, getErr := client.GetRepository(ctx, projectCode, hashID)
		if getErr != nil {
			return nil, errors.Wrapf(getErr, "get bkci repository %s", hashID)
		}
		return repo, nil
	case !errors.Is(err, bkci.RepoAlreadyExist):
		return nil, errors.Wrapf(err, "create bkci repository with url: %s, alias: %s", opts.URL, opts.Alias)
	}

	_, repositories, err := client.ListRepository(ctx, projectCode, "", bkci.PageForAllItems, bkci.PageSizeForAllItems)
	if err != nil {
		return nil, errors.Wrapf(err, "list bkci repositories for project %s", projectCode)
	}
	// 蓝盾别名忽略大小写
	existing, ok := lo.Find(
		repositories,
		func(r bkci.Repository) bool { return strings.EqualFold(r.Alias, opts.Alias) },
	)
	if !ok {
		return nil, errors.Errorf("repository with alias %s not found in bkci project %s", opts.Alias, projectCode)
	}
	return &existing, nil
}

// saveCredential 写入蓝盾凭证：已存在时更新，不存在时创建
func saveCredential(
	ctx context.Context, client bkci.Client, projectCode, credentialID string, spec RepositorySpec,
) error {
	exists, err := client.CredentialExists(ctx, projectCode, credentialID)
	if err != nil {
		return errors.Wrapf(err, "check bkci credential %s", credentialID)
	}
	desc := fmt.Sprintf(repoCredentialDescFmt, spec.Alias)
	username, password := spec.Credential.Username, spec.Credential.Password
	if exists {
		err = client.UpdateCredential(ctx, projectCode, credentialID, desc, username, password)
		return errors.Wrapf(err, "update bkci credential %s", credentialID)
	}
	err = client.CreateCredential(ctx, projectCode, credentialID, desc, username, password)
	return errors.Wrapf(err, "create bkci credential %s", credentialID)
}

// repositoryCredentialID 由别名生成固定的凭证 ID，超长时用摘要
func repositoryCredentialID(alias string) string {
	sanitized := strings.Trim(nonCredentialIDCharPattern.ReplaceAllString(alias, "_"), "_")
	if id := repoCredentialIDPrefix + sanitized; sanitized != "" && len(id) <= repoCredentialIDMaxLen {
		return id
	}
	sum := sha256.Sum256([]byte(alias))
	digestLen := repoCredentialIDMaxLen - len(repoCredentialIDPrefix)
	return repoCredentialIDPrefix + hex.EncodeToString(sum[:digestLen/2])
}
