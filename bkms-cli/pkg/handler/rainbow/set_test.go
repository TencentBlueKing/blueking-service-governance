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
	"errors"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client/mocks"
)

var _ = Describe("NormalizeURL", func() {
	It("accepts a valid https url", func() {
		got, err := NormalizeURL("https://rainbow.example.com/app")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal("https://rainbow.example.com/app"))
	})

	It("trims surrounding whitespace", func() {
		got, err := NormalizeURL("  https://rainbow.example.com/app  ")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal("https://rainbow.example.com/app"))
	})

	It("rejects a blank url", func() {
		_, err := NormalizeURL("   ")
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})

	It("rejects a non-https url", func() {
		_, err := NormalizeURL("http://rainbow.example.com/app")
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})

	It("rejects a relative url", func() {
		_, err := NormalizeURL("/app")
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})

	It("rejects a url without a host", func() {
		_, err := NormalizeURL("https:///path")
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})

	It("rejects a url with user info", func() {
		_, err := NormalizeURL("https://user:pass@rainbow.example.com/app")
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})

	It("rejects a url longer than 2048 runes", func() {
		long := "https://rainbow.example.com/" + strings.Repeat("a", 2048)
		_, err := NormalizeURL(long)
		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
	})
})

var _ = Describe("Set", func() {
	const appID = "demo"

	var (
		ctx context.Context
		cli *mocks.MockClient
	)

	BeforeEach(func() {
		ctx = context.Background()
		cli = mocks.NewMockClient(GinkgoT())
	})

	It("normalizes the url and sets the entry", func() {
		cli.EXPECT().
			SetRainbowTConf(mock.Anything, appID, "https://rainbow.example.com/app").
			Return(&client.RainbowTConfOutput{URL: "https://rainbow.example.com/app"}, nil)

		out, err := Set(ctx, cli, appID, "  https://rainbow.example.com/app  ")

		Expect(err).NotTo(HaveOccurred())
		Expect(out.URL).To(Equal("https://rainbow.example.com/app"))
	})

	It("rejects an invalid url without calling the client", func() {
		out, err := Set(ctx, cli, appID, "http://rainbow.example.com/app")

		Expect(errors.Is(err, ErrInvalidURL)).To(BeTrue())
		Expect(out).To(BeNil())
	})
})
