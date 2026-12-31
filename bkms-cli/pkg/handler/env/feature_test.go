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

package env

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("CreateFeatureEnv", func() {
	const appID = "app-1"

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListAppEnvs(mock.Anything, appID).Return([]client.Env{
			{ID: "standard-id", Name: "staging", Kind: client.EnvKindStandard, Cluster: &client.EnvClusterInfo{}},
			{
				ID: "federation-id", Name: "fed", Kind: client.EnvKindStandard,
				Cluster: &client.EnvClusterInfo{IsFederation: true},
			},
			{
				ID: "shared-id", Name: "shared", Kind: client.EnvKindStandard,
				Cluster: &client.EnvClusterInfo{IsShared: true},
			},
			{ID: "no-cluster-id", Name: "no-cluster", Kind: client.EnvKindStandard},
			{ID: "feature-id", Name: "feat-1", Kind: client.EnvKindFeature, OwnerAppID: appID},
		}, nil)
	})

	DescribeTable("resolves the source environment and passes the create options to the server",
		func(source, sourceID string, cloneEnvVars, inheritAPM bool, nsType, apmBindMode string) {
			cli.EXPECT().CreateFeatureEnv(mock.Anything, appID, client.CreateFeatureEnvBody{
				SourceEnvID: sourceID, DisplayName: "Feature", CopyEnvVars: cloneEnvVars, NsType: nsType,
				ApmBindMode: apmBindMode,
			}).Return(&client.Env{ID: "created-id", Name: "feat-2"}, nil)

			env, err := CreateFeatureEnv(ctx, cli, appID, source, "Feature", cloneEnvVars, inheritAPM)
			Expect(err).NotTo(HaveOccurred())
			Expect(env.Name).To(Equal("feat-2"))
		},
		Entry("by name without cloning", "staging", "standard-id", false, true,
			client.FeatureEnvNsTypeIndependent, client.FeatureEnvApmBindModeSource),
		Entry("by name with cloning", "staging", "standard-id", true, true,
			client.FeatureEnvNsTypeIndependent, client.FeatureEnvApmBindModeSource),
		Entry("by ID with cloning", "standard-id", "standard-id", true, true,
			client.FeatureEnvNsTypeIndependent, client.FeatureEnvApmBindModeSource),
		Entry("not inheriting the APM of the source", "staging", "standard-id", false, false,
			client.FeatureEnvNsTypeIndependent, client.FeatureEnvApmBindModeNone),
		Entry("reusing the namespace of a federation source", "fed", "federation-id", true, true,
			client.FeatureEnvNsTypeShared, client.FeatureEnvApmBindModeSource),
		Entry("reusing the namespace of a shared-cluster source", "shared", "shared-id", false, true,
			client.FeatureEnvNsTypeShared, client.FeatureEnvApmBindModeSource),
		Entry("creating an independent namespace when the source has no cluster info", "no-cluster",
			"no-cluster-id", false, true, client.FeatureEnvNsTypeIndependent, client.FeatureEnvApmBindModeSource),
	)

	It("rejects a feature environment as the source before calling the server", func() {
		_, err := CreateFeatureEnv(ctx, cli, appID, "feat-1", "Feature", true, false)
		Expect(err).To(MatchError(ContainSubstring("source environment must be a standard environment")))
	})

	It("reports an unknown source environment", func() {
		_, err := CreateFeatureEnv(ctx, cli, appID, "missing", "Feature", true, false)
		Expect(err).To(MatchError(ContainSubstring(`source environment "missing" not found`)))
	})
})
