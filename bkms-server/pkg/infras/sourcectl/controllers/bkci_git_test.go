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

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl/controllers"
)

// bkciRefQuery 记录蓝盾分支 / Tag 接口的查询参数
type bkciRefQuery struct {
	kind, projectCode, repositoryID, repositoryType string
}

// recordingRefsClient 记录分支 / Tag 查询的 stub 客户端
type recordingRefsClient struct {
	*bkci.StubApiClient

	queries []bkciRefQuery
}

func (c *recordingRefsClient) ListRepositoryBranches(
	ctx context.Context, projectCode, repositoryID, repositoryType, search string, page, pageSize int64,
) ([]bkci.RepositoryRef, error) {
	c.queries = append(c.queries, bkciRefQuery{"branch", projectCode, repositoryID, repositoryType})
	return c.StubApiClient.ListRepositoryBranches(
		ctx, projectCode, repositoryID, repositoryType, search, page, pageSize,
	)
}

func (c *recordingRefsClient) ListRepositoryTags(
	ctx context.Context, projectCode, repositoryID, repositoryType, search string, page, pageSize int64,
) ([]bkci.RepositoryRef, error) {
	c.queries = append(c.queries, bkciRefQuery{"tag", projectCode, repositoryID, repositoryType})
	return c.StubApiClient.ListRepositoryTags(ctx, projectCode, repositoryID, repositoryType, search, page, pageSize)
}

var _ = Describe("BkCIGitRepoController", func() {
	const projectCode = "stub-project"

	var (
		ctx    context.Context
		client *recordingRefsClient
	)
	user := auth.User{ID: "tester"}
	provider := testutil.BkCIGitSourceProvider()

	newRepoController := func(ref *sourcectl.BkCIRepoRef) (sourcectl.RepoController, error) {
		return sourcectl.NewRepoController(ctx, sourcectl.Repo{
			Provider: provider, URL: "https://git.example.com/group/app.git", BkCI: ref,
		})
	}
	mustNewRepoController := func(ref *sourcectl.BkCIRepoRef) sourcectl.RepoController {
		GinkgoHelper()
		controller, err := newRepoController(ref)
		Expect(err).NotTo(HaveOccurred())
		Expect(controller).To(BeAssignableToTypeOf(&controllers.BkCIGitRepoController{}))
		return controller
	}
	byName := &sourcectl.BkCIRepoRef{ProjectCode: projectCode, ID: "group/app", IDType: sourcectl.BkCIRepoIDTypeName}

	BeforeEach(func() {
		ctx = auth.WithUser(context.Background(), user)
		client = &recordingRefsClient{StubApiClient: bkci.NewStub(user)}
		mockey.Mock(bkci.New).Return(client, nil).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	It("lists branches by alias in the bkci project", func() {
		refs, err := mustNewRepoController(byName).ListRefs(ctx, sourcectl.RefsQuery{
			Kind: sourcectl.RefKindBranch, Page: 1, PageSize: 10,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(refs).To(HaveLen(1))
		Expect(refs[0].Name).To(Equal("main"))
		Expect(client.queries).To(Equal([]bkciRefQuery{{"branch", projectCode, "group/app", "NAME"}}))
	})

	It("lists tags by hash id", func() {
		byID := &sourcectl.BkCIRepoRef{ProjectCode: projectCode, ID: "hash-1", IDType: sourcectl.BkCIRepoIDTypeID}
		refs, err := mustNewRepoController(byID).ListRefs(ctx, sourcectl.RefsQuery{
			Kind: sourcectl.RefKindTag, Page: 1, PageSize: 10,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(refs[0].Path).To(Equal("refs/tags/v1.0.0"))
		Expect(client.queries).To(Equal([]bkciRefQuery{{"tag", projectCode, "hash-1", "ID"}}))
	})

	It("touches by listing one branch", func() {
		Expect(mustNewRepoController(byName).Touch(ctx)).To(Succeed())
		Expect(client.queries).To(HaveLen(1))
	})

	DescribeTable("requires the bkci repository",
		func(ref *sourcectl.BkCIRepoRef) {
			_, err := newRepoController(ref)
			Expect(err).To(MatchError(sourcectl.ErrUnsupported))
		},
		Entry("missing reference", nil),
		Entry("missing project", &sourcectl.BkCIRepoRef{ID: "group/app", IDType: sourcectl.BkCIRepoIDTypeName}),
		Entry("missing id", &sourcectl.BkCIRepoRef{ProjectCode: "p", IDType: sourcectl.BkCIRepoIDTypeName}),
	)
})
