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

package rainbow

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("View", func() {
	const appID = "demo"

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("returns the configured entry", func() {
		updatedAt := "2026-11-30T16:00:00Z"
		cli.EXPECT().
			GetRainbowTConf(mock.Anything, appID).
			Return(&client.RainbowTConfOutput{
				URL:       "https://rainbow.example.com/app",
				Updater:   "alice",
				UpdatedAt: &updatedAt,
			}, nil)

		out, err := View(ctx, cli, appID)

		Expect(err).NotTo(HaveOccurred())
		Expect(out.URL).To(Equal("https://rainbow.example.com/app"))
		Expect(out.Updater).To(Equal("alice"))
	})

	It("returns an empty url when not configured", func() {
		cli.EXPECT().
			GetRainbowTConf(mock.Anything, appID).
			Return(&client.RainbowTConfOutput{}, nil)

		out, err := View(ctx, cli, appID)

		Expect(err).NotTo(HaveOccurred())
		Expect(out.URL).To(BeEmpty())
	})
})
