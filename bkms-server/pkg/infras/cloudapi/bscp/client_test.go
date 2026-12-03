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

package bscp

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
)

var _ = Describe("EnableBSCP", func() {
	var originalCfg *config.Config

	BeforeEach(func() {
		originalCfg = config.G
		config.G = &config.Config{}
	})

	AfterEach(func() {
		config.G = originalCfg
	})

	It("should be disabled by default", func() {
		Expect(IsDisabled()).To(BeTrue())
	})

	It("should be disabled when config is not loaded", func() {
		config.G = nil
		Expect(IsDisabled()).To(BeTrue())
	})

	It("should be enabled when enableBSCP is set", func() {
		config.G.FeatureIntegrations.EnableBSCP = true
		Expect(IsDisabled()).To(BeFalse())
	})

	It("should refuse to create clients when disabled", func() {
		// stub 也不能绕过开关
		config.G.Development.UseStubBSCP = true
		user := auth.NewUserByID("admin")

		client, err := New(user)
		Expect(err).To(MatchError(ErrDisabled))
		Expect(client).To(BeNil())

		configClient, err := NewConfigClient(user)
		Expect(err).To(MatchError(ErrDisabled))
		Expect(configClient).To(BeNil())
	})

	It("should create clients when enabled", func() {
		config.G.FeatureIntegrations.EnableBSCP = true
		config.G.Development.UseStubBSCP = true
		user := auth.NewUserByID("admin")

		client, err := New(user)
		Expect(err).NotTo(HaveOccurred())
		Expect(client).NotTo(BeNil())

		configClient, err := NewConfigClient(user)
		Expect(err).NotTo(HaveOccurred())
		Expect(configClient).NotTo(BeNil())
	})
})
