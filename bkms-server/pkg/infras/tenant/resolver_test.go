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

package tenant_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("PlatformTenantID", func() {
	var origCfg *config.Config

	BeforeEach(func() {
		origCfg = config.G
		DeferCleanup(func() { config.G = origCfg })
	})

	It("returns error when global config is not loaded", func() {
		config.G = nil
		_, err := tenant.PlatformTenantID()
		Expect(err).To(HaveOccurred())
	})

	It("returns default when multi-tenant mode is disabled", func() {
		config.G = &config.Config{Tenant: config.TenantConfig{EnableMultiTenantMode: false}}
		Expect(tenant.PlatformTenantID()).To(Equal(tenant.DefaultTenantID))
	})

	It("returns system when multi-tenant mode is enabled", func() {
		config.G = &config.Config{Tenant: config.TenantConfig{EnableMultiTenantMode: true}}
		Expect(tenant.PlatformTenantID()).To(Equal(tenant.SystemTenantID))
	})
})
