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

package basicauth_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/basicauth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

const testWorkspaceID = "coderepo-ws"

var _ = Describe("Service", func() {
	const repoURL = "https://git.example.com/Group/App.git"
	const alias = "git:group/app"

	var (
		ctx context.Context
		db  *mongo.Database
	)

	rawDoc := func() bson.Raw {
		GinkgoHelper()
		var doc bson.Raw
		Expect(db.Collection(basicauth.RepositoryMeta.Collection).
			FindOne(ctx, bson.M{"workspaceID": testWorkspaceID, "alias": alias}).Decode(&doc)).To(Succeed())
		return doc
	}
	spec := func(username, password string) basicauth.Spec {
		return basicauth.Spec{
			WorkspaceID: testWorkspaceID, Provider: testutil.BareGitSourceProvider(),
			URL: repoURL, Username: username, Password: password,
		}
	}
	// save 按参数保存代码库
	save := func(spec basicauth.Spec) (*basicauth.Repository, error) {
		target, existing, err := basicauth.Draft(ctx, db, spec)
		if err != nil {
			return nil, err
		}
		return basicauth.Save(ctx, db, target, existing)
	}

	BeforeEach(func() {
		testutil.UseSourceProviders(GinkgoT(), testutil.BareGitSourceProvider())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.User{ID: "creator"})
		db = testutil.NewDB(GinkgoT())
		Expect(testutil.CleanupMetaColl(basicauth.RepositoryMeta)).To(Succeed())
	})

	It("stores the password encrypted", func() {
		saved, err := save(spec("alice", "secret"))
		Expect(err).NotTo(HaveOccurred())
		Expect(saved.Alias).To(Equal(alias))
		Expect(saved.Provider).To(Equal(testutil.BareGitSourceProviderName))
		Expect(saved.Creator).To(Equal("creator"))

		stored := rawDoc().Lookup("basicAuth", "password").StringValue()
		Expect(stored).NotTo(BeEmpty())
		Expect(stored).NotTo(Equal("secret"))

		got, err := basicauth.Get(ctx, db, testWorkspaceID, alias)
		Expect(err).NotTo(HaveOccurred())
		Expect(got.Credential).To(Equal(&basicauth.Credential{Username: "alice", Password: "secret"}))
	})

	It("saves a public repository without a credential", func() {
		saved, err := save(spec("", ""))
		Expect(err).NotTo(HaveOccurred())
		Expect(saved.Credential).To(BeNil())
		_, lookupErr := rawDoc().LookupErr("basicAuth")
		Expect(lookupErr).To(HaveOccurred())
	})

	It("rejects an incomplete credential", func() {
		_, err := save(spec("alice", ""))
		Expect(err).To(MatchError(basicauth.ErrPasswordRequired))
		_, err = save(spec("", "secret"))
		Expect(err).To(MatchError(basicauth.ErrUsernameRequired))
	})

	It("rejects an invalid url", func() {
		invalid := spec("", "")
		invalid.URL = "git@git.example.com:group/app.git"
		_, err := save(invalid)
		Expect(err).To(MatchError(sourcectl.ErrInvalidURL))
	})

	It("returns ErrRepositoryNotFound for an unknown alias", func() {
		_, err := basicauth.Get(ctx, db, testWorkspaceID, "git:unknown/app")
		Expect(err).To(MatchError(basicauth.ErrRepositoryNotFound))
	})

	Context("when the repository is saved", func() {
		BeforeEach(func() {
			_, err := save(spec("alice", "secret"))
			Expect(err).NotTo(HaveOccurred())
		})

		It("keeps the saved password when the username is unchanged", func() {
			target, existing, err := basicauth.Draft(ctx, db, spec("alice", ""))
			Expect(err).NotTo(HaveOccurred())
			Expect(target.Credential.Password).To(Equal("secret"))
			Expect(basicauth.CredentialChanged(target, existing)).To(BeFalse())
		})

		It("reports the credential change without saving", func() {
			target, existing, err := basicauth.Draft(ctx, db, spec("alice", "changed"))
			Expect(err).NotTo(HaveOccurred())
			Expect(basicauth.CredentialChanged(target, existing)).To(BeTrue())
			got, err := basicauth.Get(ctx, db, testWorkspaceID, alias)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Credential.Password).To(Equal("secret"))
		})

		It("requires the password when the username changes", func() {
			_, err := save(spec("bob", ""))
			Expect(err).To(MatchError(basicauth.ErrPasswordRequired))
		})

		It("clears the credential when the repository becomes public", func() {
			_, err := save(spec("", ""))
			Expect(err).NotTo(HaveOccurred())
			got, err := basicauth.Get(ctx, db, testWorkspaceID, alias)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Credential).To(BeNil())
			Expect(got.Creator).To(Equal("creator"))
		})
	})

	It("reports a credential change for an unsaved repository", func() {
		target, existing, err := basicauth.Draft(ctx, db, spec("", ""))
		Expect(err).NotTo(HaveOccurred())
		Expect(existing).To(BeNil())
		Expect(basicauth.CredentialChanged(target, existing)).To(BeTrue())
	})

	It("creates a repo controller that accesses the repository with the saved password", func() {
		repo := testutil.NewGitRepo(GinkgoT())
		gitSpec := basicauth.Spec{
			WorkspaceID: testWorkspaceID, Provider: testutil.BareGitSourceProvider(), URL: repo.URL,
			Username: testutil.GitServerUsername(), Password: testutil.GitServerPassword(),
		}
		_, err := save(gitSpec)
		Expect(err).NotTo(HaveOccurred())

		gitSpec.Password = ""
		target, _, err := basicauth.Draft(ctx, db, gitSpec)
		Expect(err).NotTo(HaveOccurred())
		controller, err := basicauth.NewRepoController(ctx, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(controller.Touch(ctx)).To(Succeed())
	})
})
