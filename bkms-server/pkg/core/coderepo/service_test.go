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

package coderepo_test

import (
	"context"
	"errors"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/managed"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	cloudbkci "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

const (
	testWorkspaceID = "coderepo-ws"
	testProjectCode = "coderepo-project"
	bkciRepoURL     = "https://git.example.com/group/app.git"
	bkciRepoAlias   = "group/app"
)

// recordingBkCIClient 记录蓝盾调用的 stub 客户端
type recordingBkCIClient struct {
	*cloudbkci.StubApiClient

	credentials    map[string]bool
	credentialOps  []string
	createRepoOpts []cloudbkci.CreateRepositoryOptions
	refQueries     []string
	branches       func(search string, page, pageSize int64) ([]cloudbkci.RepositoryRef, error)
}

func (c *recordingBkCIClient) CredentialExists(_ context.Context, _, credentialID string) (bool, error) {
	return c.credentials[credentialID], nil
}

func (c *recordingBkCIClient) CreateCredential(_ context.Context, _, credentialID, _, _, _ string) error {
	c.credentialOps = append(c.credentialOps, "create")
	c.credentials[credentialID] = true
	return nil
}

func (c *recordingBkCIClient) UpdateCredential(_ context.Context, _, _, _, _, password string) error {
	c.credentialOps = append(c.credentialOps, "update:"+password)
	return nil
}

func (c *recordingBkCIClient) CreateRepository(
	ctx context.Context, projectCode string, opts cloudbkci.CreateRepositoryOptions,
) (string, error) {
	c.createRepoOpts = append(c.createRepoOpts, opts)
	return c.StubApiClient.CreateRepository(ctx, projectCode, opts)
}

func (c *recordingBkCIClient) ListRepositoryBranches(
	ctx context.Context, projectCode, repositoryID, repositoryType, search string, page, pageSize int64,
) ([]cloudbkci.RepositoryRef, error) {
	c.refQueries = append(c.refQueries, projectCode+"/"+repositoryType+":"+repositoryID)
	if c.branches != nil {
		return c.branches(search, page, pageSize)
	}
	return c.StubApiClient.ListRepositoryBranches(
		ctx, projectCode, repositoryID, repositoryType, search, page, pageSize,
	)
}

var _ = Describe("Service", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		client *recordingBkCIClient
		gitURL string
	)
	user := auth.NewUserByID("creator")
	branchQuery := sourcectl.RefsQuery{Kind: sourcectl.RefKindBranch, Page: 1, PageSize: 10}
	tagQuery := sourcectl.RefsQuery{Kind: sourcectl.RefKindTag, Page: 1, PageSize: 10}

	basicAuthSpec := func(username, password string) coderepo.SaveSpec {
		return coderepo.SaveSpec{
			WorkspaceID: testWorkspaceID, Provider: testutil.BareGitSourceProviderName, URL: gitURL,
			Username: username, Password: password,
		}
	}
	bkciSpec := coderepo.SaveSpec{
		WorkspaceID: testWorkspaceID, Provider: config.LegacySourceProviderName, URL: bkciRepoURL, Alias: bkciRepoAlias,
	}
	gitAlias := func() string {
		GinkgoHelper()
		alias, err := managed.DeriveAlias(testutil.BareGitSourceProviderName, gitURL)
		Expect(err).NotTo(HaveOccurred())
		return alias
	}
	countBkCIRepos := func() int64 {
		GinkgoHelper()
		n, err := store.Of(db, bkci.RepositoryMeta).Count(ctx, bkci.ByWorkspace(testWorkspaceID))
		Expect(err).NotTo(HaveOccurred())
		return n
	}
	countManagedRepos := func() int64 {
		GinkgoHelper()
		n, err := store.Of(db, managed.RepositoryMeta).Count(ctx, managed.ByWorkspace(testWorkspaceID))
		Expect(err).NotTo(HaveOccurred())
		return n
	}

	BeforeEach(func() {
		testutil.UseSourceProviders(GinkgoT(), testutil.BkCIGitSourceProvider(), testutil.BareGitSourceProvider())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), user)
		db = testutil.NewDB(GinkgoT())
		Expect(testutil.CleanupMetaColl(managed.RepositoryMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(bkci.RepositoryMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(bkci.ProjectMeta)).To(Succeed())
		Expect(store.Of(db, bkci.ProjectMeta).Create(ctx, &bkci.Project{
			ID: "coderepo-project-id", Code: testProjectCode, WorkspaceID: testWorkspaceID,
		})).To(Succeed())

		gitURL = testutil.NewGitRepo(GinkgoT(), "v1.0.0").URL
		client = &recordingBkCIClient{StubApiClient: cloudbkci.NewStub(user), credentials: map[string]bool{}}
		mockey.Mock(cloudbkci.New).Return(client, nil).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	Describe("Save", func() {
		It("saves a bkci repository only to bkci_repositories", func() {
			Expect(coderepo.Save(ctx, db, bkciSpec)).To(Succeed())
			Expect(countBkCIRepos()).To(BeEquivalentTo(1))
			Expect(countManagedRepos()).To(BeZero())
			Expect(client.createRepoOpts).To(Equal([]cloudbkci.CreateRepositoryOptions{{
				RepoType: cloudbkci.RepoTypeCodeGit, URL: bkciRepoURL, Alias: bkciRepoAlias,
			}}))
		})

		It("requires the alias of a bkci repository", func() {
			spec := bkciSpec
			spec.Alias = ""
			Expect(coderepo.Save(ctx, db, spec)).To(MatchError(coderepo.ErrAliasRequired))
		})

		It("syncs a basic auth repository with a credential to bkci", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())
			Expect(countManagedRepos()).To(BeEquivalentTo(1))
			record, err := store.Of(db, bkci.RepositoryMeta).
				Get(ctx, bkci.ByWorkspaceAndAlias(testWorkspaceID, gitAlias()))
			Expect(err).NotTo(HaveOccurred())
			Expect(record.CredentialID).NotTo(BeEmpty())
			Expect(client.credentialOps).To(Equal([]string{"create"}))
		})

		It("updates the bkci credential only when the credential changes", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", ""))).To(Succeed())
			Expect(client.credentialOps).To(Equal([]string{"create"}))

			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "rotated"))).To(Succeed())
			Expect(client.credentialOps).To(Equal([]string{"create", "update:rotated"}))
			Expect(client.createRepoOpts).To(HaveLen(1))
		})

		It("saves a basic auth repository without a credential only to bkms", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("", ""))).To(Succeed())
			Expect(countManagedRepos()).To(BeEquivalentTo(1))
			Expect(countBkCIRepos()).To(BeZero())
			Expect(client.createRepoOpts).To(BeEmpty())
		})

		It("leaves bkms untouched when syncing to bkci fails", func() {
			Expect(testutil.CleanupMetaColl(bkci.ProjectMeta)).To(Succeed())
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).NotTo(Succeed())
			Expect(countManagedRepos()).To(BeZero())
		})

		It("rejects unknown source providers", func() {
			spec := bkciSpec
			spec.Provider = "unknown"
			Expect(coderepo.Save(ctx, db, spec)).To(MatchError(sourcectl.ErrProviderNotFound))
		})
	})

	Describe("SaveAll", func() {
		It("skips empty and duplicated repositories", func() {
			Expect(coderepo.SaveAll(ctx, db, []coderepo.SaveSpec{bkciSpec, bkciSpec, {WorkspaceID: testWorkspaceID}})).
				To(Succeed())
			Expect(client.createRepoOpts).To(HaveLen(1))
		})
	})

	Describe("EnsureBkCIRepository", func() {
		ref := func(spec coderepo.SaveSpec, alias string) coderepo.RepoRef {
			return coderepo.RepoRef{
				WorkspaceID: spec.WorkspaceID,
				Provider:    spec.Provider,
				URL:         spec.URL,
				Alias:       alias,
			}
		}

		It("registers a legacy bkci repository missing from bkci_repositories", func() {
			record, err := coderepo.EnsureBkCIRepository(ctx, db, ref(bkciSpec, bkciRepoAlias))
			Expect(err).NotTo(HaveOccurred())
			Expect(record.Alias).To(Equal(bkciRepoAlias))
			Expect(countManagedRepos()).To(BeZero())
		})

		It("returns the bkci record of a basic auth repository", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())
			record, err := coderepo.EnsureBkCIRepository(ctx, db, ref(basicAuthSpec("", ""), gitAlias()))
			Expect(err).NotTo(HaveOccurred())
			Expect(record.CredentialID).NotTo(BeEmpty())
			Expect(client.createRepoOpts).To(HaveLen(1))
		})

		It("requires a credential for a basic auth repository", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("", ""))).To(Succeed())
			_, err := coderepo.EnsureBkCIRepository(ctx, db, ref(basicAuthSpec("", ""), gitAlias()))
			Expect(err).To(MatchError(coderepo.ErrRepositoryCredentialRequired))
		})

		It("requires the basic auth repository to be saved", func() {
			_, err := coderepo.EnsureBkCIRepository(ctx, db, ref(basicAuthSpec("", ""), gitAlias()))
			Expect(err).To(MatchError(managed.ErrRepositoryNotFound))
		})
	})

	Describe("ListRefs", func() {
		It("lists refs of a basic auth repository via git by alias or bkci hash id", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec(testutil.GitServerUsername(), testutil.GitServerPassword()))).
				To(Succeed())
			refs, err := coderepo.ListRefs(
				ctx,
				db,
				testWorkspaceID,
				gitAlias(),
				sourcectl.BkCIRepoIDTypeName,
				tagQuery,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).To(HaveLen(1))
			Expect(refs[0].Name).To(Equal("v1.0.0"))

			record, err := store.Of(db, bkci.RepositoryMeta).
				Get(ctx, bkci.ByWorkspaceAndAlias(testWorkspaceID, gitAlias()))
			Expect(err).NotTo(HaveOccurred())
			refs, err = coderepo.ListRefs(ctx, db, testWorkspaceID, record.ID, sourcectl.BkCIRepoIDTypeID, tagQuery)
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).To(HaveLen(1))
			Expect(client.refQueries).To(BeEmpty())
		})

		It("lists refs of a bkci repository via bkci by alias", func() {
			refs, err := coderepo.ListRefs(
				ctx,
				db,
				testWorkspaceID,
				bkciRepoAlias,
				sourcectl.BkCIRepoIDTypeName,
				branchQuery,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).To(HaveLen(1))
			Expect(client.refQueries).To(Equal([]string{testProjectCode + "/NAME:" + bkciRepoAlias}))
		})

		It("falls back to bkci for a repository saved with a bkci provider in bkms", func() {
			Expect(store.Of(db, managed.RepositoryMeta).Create(ctx, &managed.Repository{
				WorkspaceID: testWorkspaceID, Alias: bkciRepoAlias, URL: bkciRepoURL,
				Provider: config.LegacySourceProviderName,
			})).To(Succeed())

			refs, err := coderepo.ListRefs(
				ctx, db, testWorkspaceID, bkciRepoAlias, sourcectl.BkCIRepoIDTypeName, branchQuery,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).NotTo(BeEmpty())
			Expect(client.refQueries).To(Equal([]string{testProjectCode + "/NAME:" + bkciRepoAlias}))
		})

		It("lists refs of a bkci repository via bkci by hash id, even if unknown to bkms", func() {
			Expect(coderepo.Save(ctx, db, bkciSpec)).To(Succeed())
			record, err := store.Of(db, bkci.RepositoryMeta).
				Get(ctx, bkci.ByWorkspaceAndAlias(testWorkspaceID, bkciRepoAlias))
			Expect(err).NotTo(HaveOccurred())

			_, err = coderepo.ListRefs(ctx, db, testWorkspaceID, record.ID, sourcectl.BkCIRepoIDTypeID, branchQuery)
			Expect(err).NotTo(HaveOccurred())
			_, err = coderepo.ListRefs(
				ctx,
				db,
				testWorkspaceID,
				"unknown-hash",
				sourcectl.BkCIRepoIDTypeID,
				branchQuery,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(client.refQueries).To(Equal([]string{
				testProjectCode + "/ID:" + record.ID, testProjectCode + "/ID:unknown-hash",
			}))
		})
	})

	Describe("CheckBranches", func() {
		It("registers OAuth even without previous branches and reuses the registration by ID", func() {
			_, err := coderepo.CheckBranches(ctx, db, bkciSpec, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(countBkCIRepos()).To(BeEquivalentTo(1))
			Expect(client.refQueries).To(BeEmpty())
			record, err := store.Of(db, bkci.RepositoryMeta).
				Get(ctx, bkci.ByWorkspaceAndAlias(testWorkspaceID, bkciRepoAlias))
			Expect(err).NotTo(HaveOccurred())

			client.branches = func(search string, page, size int64) ([]cloudbkci.RepositoryRef, error) {
				if search == "release" {
					return []cloudbkci.RepositoryRef{{Name: "release-1"}, {Name: "Release"}}, nil
				}
				Expect(search).To(Equal("main"))
				if page == 1 {
					return make([]cloudbkci.RepositoryRef, size), nil
				}
				return []cloudbkci.RepositoryRef{{Name: "main"}}, nil
			}
			found, err := coderepo.CheckBranches(ctx, db, bkciSpec, []string{"main", "release", "main", ""})
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(Equal(map[string]bool{"main": true, "release": false}))
			Expect(client.createRepoOpts).To(HaveLen(1))
			Expect(client.refQueries).To(HaveLen(3))
			Expect(client.refQueries).To(HaveEach(Equal(testProjectCode + "/ID:" + record.ID)))
		})

		It("returns an error after five full pages without an exact match", func() {
			client.branches = func(_ string, page, size int64) ([]cloudbkci.RepositoryRef, error) {
				Expect(page).To(BeNumerically("<=", 5))
				return make([]cloudbkci.RepositoryRef, size), nil
			}
			found, err := coderepo.CheckBranches(ctx, db, bkciSpec, []string{"main"})
			Expect(err).To(MatchError(ContainSubstring("branch search limit exceeded")))
			Expect(found).To(BeNil())
			Expect(client.refQueries).To(HaveLen(5))
		})

		It("does not interpret upstream errors as missing branches", func() {
			failure := errors.New("branch lookup failed")
			client.branches = func(string, int64, int64) ([]cloudbkci.RepositoryRef, error) { return nil, failure }
			_, err := coderepo.CheckBranches(ctx, db, bkciSpec, []string{"main"})
			Expect(err).To(MatchError(failure))
			client.branches = nil
			_, err = coderepo.CheckBranches(ctx, db, bkciSpec, []string{"main"})
			Expect(err).NotTo(HaveOccurred())
			Expect(client.createRepoOpts).To(HaveLen(1))
		})

		It("checks a bare Git draft without saving its credentials", func() {
			spec := basicAuthSpec(testutil.GitServerUsername(), testutil.GitServerPassword())
			found, err := coderepo.CheckBranches(ctx, db, spec, []string{"missing-branch"})
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(Equal(map[string]bool{"missing-branch": false}))
			found, err = coderepo.CheckBranches(ctx, db, spec, []string{"main", "main", "", "Main"})
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(Equal(map[string]bool{"main": true, "Main": false}))
			Expect(countManagedRepos()).To(BeZero())
			Expect(countBkCIRepos()).To(BeZero())
		})

		It("skips bare Git access when no branch needs checking", func() {
			spec := basicAuthSpec(testutil.GitServerUsername(), "wrong")
			found, err := coderepo.CheckBranches(ctx, db, spec, []string{""})
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(BeEmpty())
		})
	})

	Describe("DraftRepoController", func() {
		It("accesses an unsaved basic auth repository", func() {
			controller, err := coderepo.DraftRepoController(
				ctx, db, basicAuthSpec(testutil.GitServerUsername(), testutil.GitServerPassword()),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(controller.Touch(ctx)).To(Succeed())
			Expect(countManagedRepos()).To(BeZero())
		})

		It("does not support bkci repositories", func() {
			_, err := coderepo.DraftRepoController(ctx, db, bkciSpec)
			Expect(err).To(MatchError(sourcectl.ErrUnsupported))
		})
	})

	Describe("List", func() {
		listAll := func() *coderepo.ListResult {
			GinkgoHelper()
			result, err := coderepo.List(ctx, db, coderepo.ListSpec{
				WorkspaceID: testWorkspaceID, Page: 1, PageSize: 50,
			})
			Expect(err).NotTo(HaveOccurred())
			return result
		}
		find := func(result *coderepo.ListResult, alias string) *coderepo.ListedRepository {
			GinkgoHelper()
			item, ok := lo.Find(result.Items, func(i *coderepo.ListedRepository) bool { return i.Alias == alias })
			Expect(ok).To(BeTrue(), "alias %s not found", alias)
			return item
		}

		It("merges a managed repository with its bkci registration and returns the username", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())

			result := listAll()
			Expect(result.Total).To(Equal(1))
			item := find(result, gitAlias())
			Expect(item.Kind).To(Equal(coderepo.KindManaged))
			Expect(item.HasCredential).To(BeTrue())
			Expect(item.Username).To(Equal("alice"))
			Expect(item.BkCIID).NotTo(BeEmpty())
			Expect(item.BkCIType).NotTo(BeEmpty())
		})

		It("does not list a repository that only exists in bkci", func() {
			Expect(coderepo.Save(ctx, db, bkciSpec)).To(Succeed())
			Expect(listAll().Total).To(BeZero())
		})

		It("reports a public managed repository without a credential", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("", ""))).To(Succeed())

			item := find(listAll(), gitAlias())
			Expect(item.HasCredential).To(BeFalse())
			Expect(item.BkCIID).To(BeEmpty())
		})

		It("treats a legacy repository saved with a bkci provider as a bkci repository", func() {
			Expect(store.Of(db, managed.RepositoryMeta).Create(ctx, &managed.Repository{
				WorkspaceID: testWorkspaceID, Alias: "legacy/app", URL: bkciRepoURL,
				Provider: config.LegacySourceProviderName,
			})).To(Succeed())

			item := find(listAll(), "legacy/app")
			Expect(item.Kind).To(Equal(coderepo.KindBkCI))
			Expect(item.HasCredential).To(BeFalse())
		})

		It("filters by keyword", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())
			Expect(coderepo.Save(ctx, db, bkciSpec)).To(Succeed())

			byKeyword, err := coderepo.List(ctx, db, coderepo.ListSpec{
				WorkspaceID: testWorkspaceID, Keyword: "GROUP/APP", Page: 1, PageSize: 50,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(byKeyword.Total).To(BeZero())
		})

		It("paginates the filtered list", func() {
			Expect(coderepo.Save(ctx, db, basicAuthSpec("alice", "secret"))).To(Succeed())
			other := basicAuthSpec("", "")
			other.URL = "https://git.example.com/group/other.git"
			Expect(coderepo.Save(ctx, db, other)).To(Succeed())

			page, err := coderepo.List(ctx, db, coderepo.ListSpec{
				WorkspaceID: testWorkspaceID, Page: 1, PageSize: 10,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(page.Total).To(Equal(2))
			Expect(page.Items).To(HaveLen(2))

			outOfRange, err := coderepo.List(ctx, db, coderepo.ListSpec{
				WorkspaceID: testWorkspaceID, Page: 2, PageSize: 10,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(outOfRange.Total).To(Equal(2))
			Expect(outOfRange.Items).To(BeEmpty())
		})
	})
})

var _ = Describe("ResolveAlias", func() {
	It("uses the given alias for bkci repositories", func() {
		alias, err := coderepo.ResolveAlias(testutil.BkCIGitSourceProvider(), bkciRepoURL, bkciRepoAlias)
		Expect(err).NotTo(HaveOccurred())
		Expect(alias).To(Equal(bkciRepoAlias))
	})

	It("requires an alias for bkci repositories", func() {
		_, err := coderepo.ResolveAlias(testutil.BkCIGitSourceProvider(), bkciRepoURL, "")
		Expect(err).To(MatchError(coderepo.ErrAliasRequired))
	})

	It("derives the alias from the url for basic auth repositories, ignoring the given alias", func() {
		alias, err := coderepo.ResolveAlias(testutil.BareGitSourceProvider(), bkciRepoURL, "ignored")
		Expect(err).NotTo(HaveOccurred())
		Expect(alias).To(Equal("git:group/app"))
	})

	It("does not support other specs", func() {
		_, err := coderepo.ResolveAlias(sourcectl.Provider{Name: "x", Spec: "github_oauth"}, bkciRepoURL, "a")
		Expect(err).To(MatchError(sourcectl.ErrUnsupported))
	})
})
