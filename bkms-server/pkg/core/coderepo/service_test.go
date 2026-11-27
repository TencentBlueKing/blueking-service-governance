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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

const testWorkspaceID = "coderepo-ws"

var _ = Describe("Service", func() {
	var (
		ctx context.Context
		db  *mongo.Database
	)

	rawDoc := func(alias string) bson.Raw {
		GinkgoHelper()
		var doc bson.Raw
		Expect(db.Collection(coderepo.CodeRepositoryMeta.Collection).
			FindOne(ctx, bson.M{"workspaceID": testWorkspaceID, "alias": alias}).Decode(&doc)).To(Succeed())
		return doc
	}

	BeforeEach(func() {
		testutil.UseSourceProviders(
			GinkgoT(), testutil.BkCIGitSourceProvider(), testutil.BareGitSourceProvider(),
		)
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.User{ID: "creator"})
		db = testutil.NewDB(GinkgoT())
		Expect(testutil.CleanupMetaColl(coderepo.CodeRepositoryMeta)).To(Succeed())
	})

	Context("bare_git provider", func() {
		const repoURL = "https://git.example.com/Group/App.git"
		const alias = "git:group/app"

		gitSpec := func(username, password string) coderepo.SaveSpec {
			return coderepo.SaveSpec{
				WorkspaceID: testWorkspaceID, Provider: testutil.BareGitSourceProviderName,
				URL: repoURL, Username: username, Password: password,
			}
		}

		It("stores the password encrypted", func() {
			saved, err := coderepo.Save(ctx, db, gitSpec("alice", "secret"))
			Expect(err).NotTo(HaveOccurred())
			Expect(saved.Alias).To(Equal(alias))
			Expect(saved.Provider).To(Equal(testutil.BareGitSourceProviderName))
			Expect(saved.Creator).To(Equal("creator"))

			stored := rawDoc(alias).Lookup("basicAuth", "password").StringValue()
			Expect(stored).NotTo(BeEmpty())
			Expect(stored).NotTo(Equal("secret"))

			got, err := coderepo.Get(ctx, db, testWorkspaceID, alias)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.BasicAuth).To(Equal(&coderepo.BasicAuth{Username: "alice", Password: "secret"}))
		})

		It("saves a public repository without a credential", func() {
			saved, err := coderepo.Save(ctx, db, gitSpec("", ""))
			Expect(err).NotTo(HaveOccurred())
			Expect(saved.BasicAuth).To(BeNil())
			_, lookupErr := rawDoc(alias).LookupErr("basicAuth")
			Expect(lookupErr).To(HaveOccurred())
		})

		It("rejects an incomplete credential", func() {
			_, err := coderepo.Save(ctx, db, gitSpec("alice", ""))
			Expect(err).To(MatchError(coderepo.ErrPasswordRequired))
			_, err = coderepo.Save(ctx, db, gitSpec("", "secret"))
			Expect(err).To(MatchError(coderepo.ErrUsernameRequired))
		})

		It("rejects an invalid url", func() {
			spec := gitSpec("", "")
			spec.URL = "git@git.example.com:group/app.git"
			_, err := coderepo.Save(ctx, db, spec)
			Expect(err).To(MatchError(sourcectl.ErrInvalidURL))
		})

		Context("when the repository is associated", func() {
			BeforeEach(func() {
				_, err := coderepo.Save(ctx, db, gitSpec("alice", "secret"))
				Expect(err).NotTo(HaveOccurred())
			})

			It("keeps the saved password when the username is unchanged", func() {
				saved, err := coderepo.Save(ctx, db, gitSpec("alice", ""))
				Expect(err).NotTo(HaveOccurred())
				Expect(saved.BasicAuth.Password).To(Equal("secret"))
			})

			It("requires the password when the username changes", func() {
				_, err := coderepo.Save(ctx, db, gitSpec("bob", ""))
				Expect(err).To(MatchError(coderepo.ErrPasswordRequired))
			})

			It("clears the credential when the repository becomes public", func() {
				_, err := coderepo.Save(ctx, db, gitSpec("", ""))
				Expect(err).NotTo(HaveOccurred())
				got, err := coderepo.Get(ctx, db, testWorkspaceID, alias)
				Expect(err).NotTo(HaveOccurred())
				Expect(got.BasicAuth).To(BeNil())
				Expect(got.Creator).To(Equal("creator"))
			})

			It("drafts with the saved password without saving", func() {
				draft, err := coderepo.Draft(ctx, db, gitSpec("alice", ""))
				Expect(err).NotTo(HaveOccurred())
				Expect(draft.BasicAuth).To(Equal(&coderepo.BasicAuth{Username: "alice", Password: "secret"}))

				draft, err = coderepo.Draft(ctx, db, gitSpec("alice", "changed"))
				Expect(err).NotTo(HaveOccurred())
				Expect(draft.BasicAuth.Password).To(Equal("changed"))
				got, err := coderepo.Get(ctx, db, testWorkspaceID, alias)
				Expect(err).NotTo(HaveOccurred())
				Expect(got.BasicAuth.Password).To(Equal("secret"))
			})
		})

		It("creates a repo controller that accesses the repository with the saved password", func() {
			repo := testutil.NewGitRepo(GinkgoT())
			spec := coderepo.SaveSpec{
				WorkspaceID: testWorkspaceID, Provider: testutil.BareGitSourceProviderName, URL: repo.URL,
				Username: testutil.GitServerUsername(), Password: testutil.GitServerPassword(),
			}
			_, err := coderepo.Save(ctx, db, spec)
			Expect(err).NotTo(HaveOccurred())

			spec.Password = ""
			draft, err := coderepo.Draft(ctx, db, spec)
			Expect(err).NotTo(HaveOccurred())
			controller, err := coderepo.NewRepoController(ctx, draft)
			Expect(err).NotTo(HaveOccurred())
			Expect(controller.Touch(ctx)).To(Succeed())
		})
	})

	Context("bkci_git provider", func() {
		tgitSpec := func(repoURL string) coderepo.SaveSpec {
			return coderepo.SaveSpec{
				WorkspaceID: testWorkspaceID, Provider: config.LegacySourceProviderName, URL: repoURL, Alias: "group/app",
			}
		}

		It("saves the repository without a credential", func() {
			spec := tgitSpec("https://git.example.com/group/app.git")
			spec.Username, spec.Password = "ignored", "ignored"
			saved, err := coderepo.Save(ctx, db, spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(saved.Provider).To(Equal(config.LegacySourceProviderName))
			Expect(saved.BasicAuth).To(BeNil())
		})

		It("treats the legacy GitHub type as the default provider", func() {
			spec := tgitSpec("https://github.com/group/app.git")
			spec.Provider = sourcectl.LegacyTypeGitHub
			saved, err := coderepo.Save(ctx, db, spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(saved.Provider).To(Equal(config.LegacySourceProviderName))
		})

		It("updates the url of an associated repository", func() {
			_, err := coderepo.Save(ctx, db, tgitSpec("https://git.example.com/group/app.git"))
			Expect(err).NotTo(HaveOccurred())

			_, err = coderepo.Save(ctx, db, tgitSpec("https://git.example.com/group/app-renamed.git"))
			Expect(err).NotTo(HaveOccurred())
			got, err := coderepo.Get(ctx, db, testWorkspaceID, "group/app")
			Expect(err).NotTo(HaveOccurred())
			Expect(got.URL).To(Equal("https://git.example.com/group/app-renamed.git"))
			Expect(got.Creator).To(Equal("creator"))
		})

		It("has no repo controller yet", func() {
			draft, err := coderepo.Draft(ctx, db, tgitSpec("https://git.example.com/group/app.git"))
			Expect(err).NotTo(HaveOccurred())
			_, err = coderepo.NewRepoController(ctx, draft)
			Expect(err).To(MatchError(sourcectl.ErrUnsupported))
		})
	})
})
