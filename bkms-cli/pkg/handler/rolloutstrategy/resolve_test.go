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

package rolloutstrategy

import (
	"context"
	"errors"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

func TestRolloutStrategy(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "pkg/handler/rolloutstrategy Suite")
}

var _ = Describe("Resolve", func() {
	ctx := context.Background()
	strategies := []client.RolloutStrategy{
		{ID: "6b1cb48f1bb0657ff5b0035e", Name: "careful-rollout"},
		{ID: "000000000000000000000003", Name: "Three-batch gray release", IsBuiltin: true},
	}

	It("resolves a strategy by ID with a single detail request", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetRolloutStrategy(ctx, "ws-1", "6b1cb48f1bb0657ff5b0035e").
			Return(&strategies[0], nil).Once()

		resolved, err := Resolve(ctx, cli, "ws-1", "6b1cb48f1bb0657ff5b0035e")
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Name).To(Equal("careful-rollout"))
	})

	It("returns an error when the ID does not exist", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().GetRolloutStrategy(ctx, "ws-1", "6b1cb48f1bb0657ff5b0035f").
			Return(nil, errors.New("release strategy not found")).Once()

		_, err := Resolve(ctx, cli, "ws-1", "6b1cb48f1bb0657ff5b0035f")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not found"))
	})

	It("resolves a strategy by exact name", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").Return(strategies, nil).Once()

		resolved, err := Resolve(ctx, cli, "ws-1", "careful-rollout")
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.ID).To(Equal("6b1cb48f1bb0657ff5b0035e"))
	})

	It("trims surrounding whitespace", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").Return(strategies, nil).Once()

		resolved, err := Resolve(ctx, cli, "ws-1", "  careful-rollout  ")
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.ID).To(Equal("6b1cb48f1bb0657ff5b0035e"))
	})

	It("returns an error when the name does not exist", func() {
		cli := mocks.NewMockClient(GinkgoT())
		cli.EXPECT().ListRolloutStrategies(ctx, "ws-1").Return(strategies, nil).Once()

		_, err := Resolve(ctx, cli, "ws-1", "missing")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not found"))
	})

	It("rejects an empty input without requesting strategies", func() {
		cli := mocks.NewMockClient(GinkgoT())

		_, err := Resolve(ctx, cli, "ws-1", "   ")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("required"))
	})
})

var _ = DescribeTable("isStrategyID",
	func(input string, expected bool) {
		Expect(isStrategyID(input)).To(Equal(expected))
	},
	Entry("lowercase ObjectID", "6b1cb48f1bb0657ff5b0035e", true),
	Entry("builtin-style ObjectID", "000000000000000000000004", true),
	Entry("uppercase hex is treated as a name", "6B1CB48F1BB0657FF5B0035E", false),
	Entry("23 characters", "6b1cb48f1bb0657ff5b0035", false),
	Entry("25 characters", "6b1cb48f1bb0657ff5b0035ee", false),
	Entry("non-hex character", "6b1cb48f1bb0657ff5b0035g", false),
	Entry("strategy name", "careful-rollout", false),
)
