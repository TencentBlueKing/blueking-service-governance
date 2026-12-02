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

package sourcectl_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

var (
	tgit    = testutil.BkCIGitSourceProvider()
	gitRepo = testutil.BareGitSourceProvider()
)

// useProviders 在当前用例内替换生效的代码源
func useProviders(providers ...sourcectl.Provider) {
	GinkgoHelper()
	testutil.UseSourceProviders(GinkgoT(), providers...)
}

var _ = Describe("Provider", func() {
	It("lists enabled providers only", func() {
		disabled := gitRepo
		disabled.Name, disabled.Enabled = "Disabled", false
		useProviders(gitRepo, disabled, tgit)
		Expect(sourcectl.Providers()).To(Equal([]sourcectl.Provider{gitRepo, tgit}))
	})

	It("prefers a bkci_git provider as the default", func() {
		useProviders(gitRepo, tgit)
		Expect(sourcectl.Default()).To(Equal(tgit))
	})

	It("falls back to the first enabled provider when no bkci_git one is enabled", func() {
		useProviders(gitRepo)
		Expect(sourcectl.Default()).To(Equal(gitRepo))
	})

	DescribeTable(
		"resolves the provider by name",
		func(providers []sourcectl.Provider, name, expected string) {
			useProviders(providers...)
			provider, err := sourcectl.Resolve(name)
			Expect(err).NotTo(HaveOccurred())
			Expect(provider.Name).To(Equal(expected))
		},
		Entry("configured name", []sourcectl.Provider{tgit, gitRepo}, gitRepo.Name, gitRepo.Name),
		Entry("empty name", []sourcectl.Provider{tgit, gitRepo}, "", tgit.Name),
		Entry("legacy GitHub", []sourcectl.Provider{tgit, gitRepo}, sourcectl.LegacyTypeGitHub, tgit.Name),
		Entry(
			"legacy TGit not configured",
			[]sourcectl.Provider{gitRepo},
			config.LegacySourceProviderName,
			gitRepo.Name,
		),
	)

	It("rejects unknown or disabled providers", func() {
		disabled := gitRepo
		disabled.Enabled = false
		useProviders(tgit, disabled)
		_, err := sourcectl.Resolve(gitRepo.Name)
		Expect(err).To(MatchError(sourcectl.ErrProviderNotFound))
		_, err = sourcectl.Resolve("SVN")
		Expect(err).To(MatchError(sourcectl.ErrProviderNotFound))
	})
})

var _ = Describe("BasicTypeOf", func() {
	It("derives the repository protocol from the spec", func() {
		Expect(sourcectl.BasicTypeOf(gitRepo)).To(Equal(sourcectl.BasicTypeGit))
		Expect(sourcectl.BasicTypeOf(tgit)).To(Equal(sourcectl.BasicTypeGit))
	})
})

var _ = Describe("ValidateURL", func() {
	It("accepts an http(s) url ending with .git", func() {
		Expect(sourcectl.ValidateURL(gitRepo, "https://git.example.com/group/app.git")).To(Succeed())
		Expect(sourcectl.ValidateURL(gitRepo, "http://git.example.com/group/app.GIT")).To(Succeed())
	})

	DescribeTable("rejects invalid urls",
		func(repoURL string) {
			Expect(sourcectl.ValidateURL(gitRepo, repoURL)).To(MatchError(sourcectl.ErrInvalidURL))
		},
		Entry("ssh url", "git@git.example.com:group/app.git"),
		Entry("ftp scheme", "ftp://git.example.com/group/app.git"),
		Entry("empty host", "https:///group/app.git"),
		Entry("embedded credentials", "https://u:p@git.example.com/group/app.git"),
		Entry("without .git suffix", "https://git.example.com/group/app"),
	)

	It("returns ErrUnsupported for an unknown spec", func() {
		unknown := gitRepo
		unknown.Spec = "bare_svn"
		Expect(sourcectl.ValidateURL(unknown, "https://svn.example.com/app")).To(MatchError(sourcectl.ErrUnsupported))
	})
})
