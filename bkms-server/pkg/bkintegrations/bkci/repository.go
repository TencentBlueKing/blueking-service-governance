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
	if spec.Credential == nil || !spec.UpdateCredential {
		return existing, nil
	}
	s, err := m.newSession(ctx)
	if err != nil {
		return nil, err
	}
	if err = s.saveCredential(ctx, existing.CredentialID, spec, true); err != nil {
		return nil, err
	}
	return existing, nil
}

// create 登记代码库到蓝盾并保存记录
func (m *RepositoryManager) create(ctx context.Context, spec RepositorySpec) (*Repository, error) {
	s, err := m.newSession(ctx)
	if err != nil {
		return nil, err
	}
	credentialID := spec.credentialID()
	if credentialID != "" {
		if err = s.saveCredential(ctx, credentialID, spec, false); err != nil {
			return nil, err
		}
	}
	hashID, err := s.createOrReuse(ctx, bkci.CreateRepositoryOptions{
		RepoType: spec.repoType(), URL: spec.URL, Alias: spec.Alias, CredentialID: credentialID,
	})
	if err != nil {
		return nil, err
	}
	bkciRepo, err := s.client.GetRepository(ctx, s.project.Code, hashID)
	if err != nil {
		return nil, errors.Wrapf(err, "get bkci repository %s in bkci project %s", hashID, s.project.Code)
	}
	record := &Repository{
		ID:           hashID,
		Alias:        spec.Alias,
		URL:          bkciRepo.Url,
		Type:         bkciRepo.Type,
		WorkspaceID:  m.workspaceID,
		ProjectCode:  s.project.Code,
		CredentialID: credentialID,
		Creator:      s.user.ID,
	}
	if err = store.Of(m.db, RepositoryMeta).Create(ctx, record); err != nil {
		return nil, errors.Wrapf(err, "insert bkci repository %s to db", spec.Alias)
	}
	return record, nil
}

// repositorySession 调用蓝盾接口所需的项目与客户端
type repositorySession struct {
	client  bkci.Client
	project *Project
	user    auth.User
}

func (m *RepositoryManager) newSession(ctx context.Context) (*repositorySession, error) {
	project, err := store.Of(m.db, ProjectMeta).Get(ctx, ByWorkspace(m.workspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get project by workspace %s", m.workspaceID)
	}
	user := auth.MustGetUser(ctx)
	client, err := bkci.New(user)
	if err != nil {
		return nil, errors.Wrap(err, "create bkci client")
	}
	return &repositorySession{client: client, project: project, user: user}, nil
}

// createOrReuse 创建蓝盾代码库，别名已存在时复用
func (s *repositorySession) createOrReuse(ctx context.Context, opts bkci.CreateRepositoryOptions) (string, error) {
	hashID, err := s.client.CreateRepository(ctx, s.project.Code, opts)
	if err == nil {
		return hashID, nil
	}
	if !errors.Is(err, bkci.RepoAlreadyExist) {
		return "", errors.Wrapf(err, "create bkci repository with url: %s, alias: %s", opts.URL, opts.Alias)
	}
	_, repositories, err := s.client.ListRepository(
		ctx, s.project.Code, "", bkci.PageForAllItems, bkci.PageSizeForAllItems,
	)
	if err != nil {
		return "", errors.Wrapf(err, "list bkci repositories for project %s", s.project.Code)
	}
	// 蓝盾别名忽略大小写
	existing, ok := lo.Find(
		repositories,
		func(r bkci.Repository) bool { return strings.EqualFold(r.Alias, opts.Alias) },
	)
	if !ok {
		return "", errors.Errorf("repository with alias %s not found in bkci project %s", opts.Alias, s.project.Code)
	}
	return existing.ID, nil
}

// saveCredential 写入蓝盾凭证：exists 为 true 时先更新，否则先创建；失败时（凭证被删除，或上次登记中途失败残留）再换另一种方式
func (s *repositorySession) saveCredential(
	ctx context.Context, credentialID string, spec RepositorySpec, exists bool,
) error {
	desc := fmt.Sprintf(repoCredentialDescFmt, spec.Alias)
	username, password := spec.Credential.Username, spec.Credential.Password
	create := func() error {
		return s.client.CreateCredential(ctx, s.project.Code, credentialID, desc, username, password)
	}
	update := func() error {
		return s.client.UpdateCredential(ctx, s.project.Code, credentialID, desc, username, password)
	}
	first, second := create, update
	if exists {
		first, second = update, create
	}
	firstErr := first()
	if firstErr == nil {
		return nil
	}
	if err := second(); err != nil {
		return errors.Wrapf(err, "save credential %s of repository %s in bkci (exists: %t, first try: %v)",
			credentialID, spec.Alias, exists, firstErr)
	}
	return nil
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
