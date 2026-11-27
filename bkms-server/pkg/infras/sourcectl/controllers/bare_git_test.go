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

package controllers_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/controllers"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/git"
)

var _ = Describe("BareGitRepoController", func() {
	ctx := context.Background()
	provider := testutil.BareGitSourceProvider()
	auth := func() *sourcectl.BasicAuth {
		return &sourcectl.BasicAuth{Username: testutil.GitServerUsername(), Password: testutil.GitServerPassword()}
	}
	newRepoController := func(repoURL string, auth *sourcectl.BasicAuth) sourcectl.RepoController {
		GinkgoHelper()
		controller, err := sourcectl.NewRepoController(
			ctx,
			sourcectl.Repo{Provider: provider, URL: repoURL, Auth: auth},
		)
		Expect(err).NotTo(HaveOccurred())
		return controller
	}
	names := func(refs []sourcectl.Ref) []string {
		return lo.Map(refs, func(ref sourcectl.Ref, _ int) string { return ref.Name })
	}

	Describe("ListRefs", func() {
		var controller sourcectl.RepoController

		BeforeEach(func() {
			repo := testutil.NewGitRepo(GinkgoT(), "v1.2.0", "v1.10.0", "latest")
			repo.NewGitBranch(GinkgoT(), "feature-a")
			repo.NewGitBranch(GinkgoT(), "aaa")
			controller = newRepoController(repo.URL, auth())
		})

		It("lists branches with the default branch first", func() {
			refs, err := controller.ListRefs(
				ctx,
				sourcectl.RefsQuery{Kind: sourcectl.RefKindBranch, Page: 1, PageSize: 10},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(names(refs)).To(Equal([]string{"main", "aaa", "feature-a"}))
			Expect(refs[0].Path).To(Equal("refs/heads/main"))
			Expect(refs[0].SHA).NotTo(BeEmpty())
		})

		It("lists tags with semver tags descending first", func() {
			refs, err := controller.ListRefs(
				ctx,
				sourcectl.RefsQuery{Kind: sourcectl.RefKindTag, Page: 1, PageSize: 10},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(names(refs)).To(Equal([]string{"v1.10.0", "v1.2.0", "latest"}))
		})

		It("filters by keyword ignoring case and paginates", func() {
			refs, err := controller.ListRefs(ctx, sourcectl.RefsQuery{
				Kind: sourcectl.RefKindTag, Search: "V1", Page: 2, PageSize: 1,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(names(refs)).To(Equal([]string{"v1.2.0"}))

			refs, err = controller.ListRefs(
				ctx,
				sourcectl.RefsQuery{Kind: sourcectl.RefKindTag, Page: 5, PageSize: 10},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(refs).To(BeEmpty())
		})
	})

	Describe("Touch", func() {
		It("accesses a public repository anonymously", func() {
			repo := testutil.NewPublicGitRepo(GinkgoT())
			Expect(newRepoController(repo.URL, nil).Touch(ctx)).To(Succeed())
		})

		It("returns ErrAuthFailed for a private repository without credentials", func() {
			repo := testutil.NewGitRepo(GinkgoT())
			Expect(newRepoController(repo.URL, nil).Touch(ctx)).To(MatchError(sourcectl.ErrAuthFailed))
		})

		It("returns ErrAuthFailed for a wrong password", func() {
			repo := testutil.NewGitRepo(GinkgoT())
			wrong := &sourcectl.BasicAuth{Username: testutil.GitServerUsername(), Password: "wrong"}
			Expect(newRepoController(repo.URL, wrong).Touch(ctx)).To(MatchError(sourcectl.ErrAuthFailed))
		})

		It("returns ErrUnreachable for a missing repository", func() {
			repoURL := testutil.GitServerURL() + "/" + testutil.GitServerUsername() + "/not-exist.git"
			Expect(newRepoController(repoURL, auth()).Touch(ctx)).To(MatchError(sourcectl.ErrUnreachable))
		})
	})

	It("rejects an invalid repository url", func() {
		_, err := sourcectl.NewRepoController(
			ctx,
			sourcectl.Repo{Provider: provider, URL: "git@git.example.com:group/app.git"},
		)
		Expect(err).To(MatchError(sourcectl.ErrInvalidURL))
	})
})

var _ = Describe("sort", func() {
	refs := func(names ...string) []git.Ref {
		return lo.Map(names, func(name string, _ int) git.Ref { return git.Ref{Name: name} })
	}
	names := func(refs []git.Ref) []string {
		return lo.Map(refs, func(ref git.Ref, _ int) string { return ref.Name })
	}

	DescribeTable("SortBranches puts the default branch first and sorts the rest by name",
		func(input []string, defaultBranch string, expected []string) {
			branches := refs(input...)
			controllers.SortBranches(branches, defaultBranch)
			Expect(names(branches)).To(Equal(expected))
		},
		Entry("default branch in the middle", []string{"b", "main", "a"}, "main", []string{"main", "a", "b"}),
		Entry("no default branch", []string{"b", "a"}, "", []string{"a", "b"}),
		Entry("default branch not listed", []string{"b", "a"}, "main", []string{"a", "b"}),
	)

	DescribeTable(
		"SortTagsDesc puts semver tags newest first, then other tags by name descending",
		func(input, expected []string) {
			tags := refs(input...)
			controllers.SortTagsDesc(tags)
			Expect(names(tags)).To(Equal(expected))
		},
		Entry(
			"semver compared numerically",
			[]string{"v1.2.0", "v1.10.0", "v1.9.1"},
			[]string{"v1.10.0", "v1.9.1", "v1.2.0"},
		),
		Entry("semver before others", []string{"latest", "v1.0.0", "beta"}, []string{"v1.0.0", "latest", "beta"}),
		Entry("prerelease after release", []string{"v1.0.0-rc.1", "v1.0.0"}, []string{"v1.0.0", "v1.0.0-rc.1"}),
	)
})
