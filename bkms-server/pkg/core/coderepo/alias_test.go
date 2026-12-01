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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
)

var _ = Describe("ResolveAlias", func() {
	tgit := testutil.BkCIGitSourceProvider()
	gitRepo := testutil.BareGitSourceProvider()

	It("uses the given alias for bkci_git repositories", func() {
		alias, err := coderepo.ResolveAlias(tgit, "https://git.example.com/group/app.git", "group/app")
		Expect(err).NotTo(HaveOccurred())
		Expect(alias).To(Equal("group/app"))
	})

	It("requires an alias for bkci_git repositories", func() {
		_, err := coderepo.ResolveAlias(tgit, "https://git.example.com/group/app.git", "")
		Expect(err).To(MatchError(coderepo.ErrAliasRequired))
	})

	It("derives the alias from the url for other repositories, ignoring the given alias", func() {
		alias, err := coderepo.ResolveAlias(gitRepo, "https://git.example.com/group/app.git", "ignored")
		Expect(err).NotTo(HaveOccurred())
		Expect(alias).To(Equal("git:group/app"))
	})
})

var _ = Describe("DeriveAlias", func() {
	DescribeTable("derives a lowercase alias from the provider name and repository path",
		func(providerName, repoURL, expected string) {
			alias, err := coderepo.DeriveAlias(providerName, repoURL)
			Expect(err).NotTo(HaveOccurred())
			Expect(alias).To(Equal(expected))
		},
		Entry("with .git suffix", "Git", "https://git.example.com/Group/App.git", "git:group/app"),
		Entry("with uppercase .GIT suffix", "Git", "https://git.example.com/group/app.GIT", "git:group/app"),
		Entry("without suffix", "Git", "https://git.example.com/group/sub/app", "git:group/sub/app"),
		Entry("trailing slash", "Git", "http://git.example.com/group/app.git/", "git:group/app"),
		Entry("host and port ignored", "GitLab", "https://git.example.com:8443/group/app.git", "gitlab:group/app"),
	)

	DescribeTable("rejects urls that cannot derive an alias",
		func(repoURL string) {
			_, err := coderepo.DeriveAlias("Git", repoURL)
			Expect(err).To(MatchError(coderepo.ErrAliasInvalid))
		},
		Entry("unparsable url", "git@git.example.com:group/app.git"),
		Entry("empty path", "https://git.example.com/"),
		Entry("only .git", "https://git.example.com/.git"),
		Entry("too long", "https://git.example.com/"+strings.Repeat("a", 256)),
	)
})
