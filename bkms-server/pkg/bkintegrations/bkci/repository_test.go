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

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	cloudbkci "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// recordingBkCIClient 记录凭证与代码库调用的 stub 客户端
type recordingBkCIClient struct {
	*cloudbkci.StubApiClient

	// credentials 已存在的凭证：凭证 ID -> 密码
	credentials    map[string]string
	credentialOps  []string
	createRepoOpts []cloudbkci.CreateRepositoryOptions
}

func newRecordingBkCIClient() *recordingBkCIClient {
	return &recordingBkCIClient{
		StubApiClient: cloudbkci.NewStub(mockUser()),
		credentials:   map[string]string{},
	}
}

func (c *recordingBkCIClient) CredentialExists(_ context.Context, _, credentialID string) (bool, error) {
	_, ok := c.credentials[credentialID]
	return ok, nil
}

// CreateCredential 凭证已存在时报错，与蓝盾一致
func (c *recordingBkCIClient) CreateCredential(_ context.Context, _, credentialID, _, _, password string) error {
	c.credentialOps = append(c.credentialOps, "create")
	if _, ok := c.credentials[credentialID]; ok {
		return errors.New("credential already exists")
	}
	c.credentials[credentialID] = password
	return nil
}

// UpdateCredential 凭证不存在时报错，与蓝盾一致
func (c *recordingBkCIClient) UpdateCredential(_ context.Context, _, credentialID, _, _, password string) error {
	c.credentialOps = append(c.credentialOps, "update")
	if _, ok := c.credentials[credentialID]; !ok {
		return errors.New("credential not found")
	}
	c.credentials[credentialID] = password
	return nil
}

func (c *recordingBkCIClient) CreateRepository(
	ctx context.Context, projectCode string, opts cloudbkci.CreateRepositoryOptions,
) (string, error) {
	c.createRepoOpts = append(c.createRepoOpts, opts)
	return c.StubApiClient.CreateRepository(ctx, projectCode, opts)
}

var _ = Describe("RepositoryManager", func() {
	const repoURL = "https://git.example.com/group/app.git"

	var (
		ctx     context.Context
		db      *mongo.Database
		client  *recordingBkCIClient
		manager *RepositoryManager
	)

	BeforeEach(func() {
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), mockUser())
		db = testutil.NewDB(GinkgoT())
		projectStore, _, _ := setupManagerTestStores()
		Expect(projectStore.Create(ctx, mockProject())).To(Succeed())
		Expect(testutil.CleanupMetaColl(RepositoryMeta)).To(Succeed())
		manager = NewRepositoryManager(db, managerTestWorkspaceID)

		client = newRecordingBkCIClient()
		mockey.Mock(cloudbkci.New).Return(client, nil).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	credentialSpec := func(password string, update bool) RepositorySpec {
		return RepositorySpec{
			URL: repoURL, Alias: "git:group/app",
			Credential:       &RepositoryCredential{Username: "alice", Password: password},
			UpdateCredential: update,
		}
	}

	It("registers a repository with oauth only once", func() {
		record, err := manager.Initialize(ctx, repoURL, "group/app")
		Expect(err).NotTo(HaveOccurred())
		Expect(record.CredentialID).To(BeEmpty())
		Expect(record.ProjectCode).To(Equal(mockProject().Code))

		_, err = manager.Initialize(ctx, repoURL, "group/app")
		Expect(err).NotTo(HaveOccurred())
		Expect(client.createRepoOpts).To(Equal([]cloudbkci.CreateRepositoryOptions{{
			RepoType: cloudbkci.RepoTypeCodeGit, URL: repoURL, Alias: "group/app",
		}}))
		Expect(client.credentialOps).To(BeEmpty())
	})

	It("registers a repository with a credential", func() {
		record, err := manager.Ensure(ctx, credentialSpec("secret", true))
		Expect(err).NotTo(HaveOccurred())
		credentialID := repositoryCredentialID("git:group/app")
		Expect(record.CredentialID).To(Equal(credentialID))
		Expect(client.createRepoOpts).To(Equal([]cloudbkci.CreateRepositoryOptions{{
			RepoType: cloudbkci.RepoTypeCodeTGit, URL: repoURL, Alias: "git:group/app", CredentialID: credentialID,
		}}))
		Expect(client.credentials[credentialID]).To(Equal("secret"))

		stored, err := store.Of(db, RepositoryMeta).
			Get(ctx, ByWorkspaceAndAlias(managerTestWorkspaceID, "git:group/app"))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.CredentialID).To(Equal(credentialID))
	})

	It("updates a leftover credential with the same id", func() {
		credentialID := repositoryCredentialID("git:group/app")
		client.credentials[credentialID] = "old"

		_, err := manager.Ensure(ctx, credentialSpec("secret", false))
		Expect(err).NotTo(HaveOccurred())
		Expect(client.credentialOps).To(Equal([]string{"update"}))
		Expect(client.credentials[credentialID]).To(Equal("secret"))
	})

	Context("when the repository is registered with a credential", func() {
		BeforeEach(func() {
			_, err := manager.Ensure(ctx, credentialSpec("secret", true))
			Expect(err).NotTo(HaveOccurred())
			client.credentialOps = nil
		})

		It("updates the credential when asked", func() {
			_, err := manager.Ensure(ctx, credentialSpec("rotated", true))
			Expect(err).NotTo(HaveOccurred())
			Expect(client.credentialOps).To(Equal([]string{"update"}))
			Expect(client.credentials[repositoryCredentialID("git:group/app")]).To(Equal("rotated"))
			Expect(client.createRepoOpts).To(HaveLen(1))
		})

		It("recreates the credential deleted in bkci", func() {
			delete(client.credentials, repositoryCredentialID("git:group/app"))
			_, err := manager.Ensure(ctx, credentialSpec("rotated", true))
			Expect(err).NotTo(HaveOccurred())
			Expect(client.credentialOps).To(Equal([]string{"create"}))
			Expect(client.credentials[repositoryCredentialID("git:group/app")]).To(Equal("rotated"))
		})

		It("leaves the credential untouched otherwise", func() {
			_, err := manager.Ensure(ctx, credentialSpec("rotated", false))
			Expect(err).NotTo(HaveOccurred())
			Expect(client.credentialOps).To(BeEmpty())
			Expect(client.createRepoOpts).To(HaveLen(1))
		})

		It("rejects registering it again with oauth", func() {
			_, err := manager.Initialize(ctx, repoURL, "git:group/app")
			Expect(err).To(MatchError(ContainSubstring("is bound with credential")))
		})
	})

	It("reuses the existing record on concurrent duplicate insert", func() {
		first, err := manager.Initialize(ctx, repoURL, "group/app")
		Expect(err).NotTo(HaveOccurred())

		record, err := manager.create(ctx, RepositorySpec{URL: repoURL, Alias: "group/app"})
		Expect(err).NotTo(HaveOccurred())
		Expect(record.ID).To(Equal(first.ID))
	})

	It("preserves a project repository ID conflict under another alias", func() {
		projectCode := mockProject().Code
		other := RepositorySpec{URL: repoURL, Alias: "group/other"}
		otherID, err := cloudbkci.NewStub(mockUser()).CreateRepository(
			ctx, projectCode, cloudbkci.CreateRepositoryOptions{URL: other.URL, Alias: other.Alias},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(store.Of(db, RepositoryMeta).Create(ctx, &Repository{
			ID: otherID, Alias: "previous-name", URL: repoURL,
			WorkspaceID: managerTestWorkspaceID, ProjectCode: projectCode,
		})).To(Succeed())
		_, err = manager.create(ctx, other)
		Expect(err).To(MatchError(store.ErrDuplicate))
	})

	It("preserves duplicate errors for credential registrations", func() {
		spec := credentialSpec("secret", false)
		_, err := manager.Ensure(ctx, spec)
		Expect(err).NotTo(HaveOccurred())
		_, err = manager.create(ctx, spec)
		Expect(err).To(MatchError(store.ErrDuplicate))
	})

	It("rejects concurrent duplicate insert when credential binding differs", func() {
		err := store.Of(db, RepositoryMeta).Create(ctx, &Repository{
			ID: "concurrent-cred-id", Alias: "git:group/app", URL: repoURL,
			Type: cloudbkci.RepoTypeCodeTGit, WorkspaceID: managerTestWorkspaceID,
			ProjectCode: mockProject().Code, CredentialID: repositoryCredentialID("git:group/app"),
		})
		Expect(err).NotTo(HaveOccurred())

		_, err = manager.create(ctx, RepositorySpec{URL: repoURL, Alias: "git:group/app"})
		Expect(err).To(MatchError(store.ErrDuplicate))
	})
})
