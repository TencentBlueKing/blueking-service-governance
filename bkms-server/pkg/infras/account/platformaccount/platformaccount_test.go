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

package platformaccount

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("platform account", func() {
	var originCfg *config.Config
	user := auth.NewUser(
		userprofile.Profile{Username: "alice", TenantID: "tenant-a"},
		auth.UserCredential{BkTicket: "ticket"},
	)
	tenantACtx := tenant.WithTenantID(auth.WithUser(context.Background(), user), "tenant-a")
	tenantBCtx := tenant.WithTenantID(auth.WithUser(context.Background(), user), "tenant-b")
	tenantCCtx := tenant.WithTenantID(auth.WithUser(context.Background(), user), "tenant-c")
	noTenantUserCtx := auth.WithUser(context.Background(), user)

	BeforeEach(func() {
		originCfg = config.G
		config.G = &config.Config{}
		DeferCleanup(func() { config.G = originCfg })
	})

	It("uses the current user when the account is not enabled", func() {
		// 填了账号但没有开启开关，仍视为未启用
		config.G.PlatformAccount = config.PlatformAccountConfig{
			Accounts: []config.PlatformAccountItem{
				{TenantID: "tenant-a", Username: "bkms-a", AccessToken: "token-a"},
			},
		}

		_, ok := Get(tenantACtx)
		Expect(ok).To(BeFalse())
		caller, err := GetCaller(tenantACtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(caller).To(Equal(user))
		Expect(MustGetCaller(tenantACtx)).To(Equal(user))
	})

	It("fails without a current user when the account is not enabled", func() {
		_, err := GetCaller(context.Background())
		Expect(err).To(HaveOccurred())
		Expect(func() { MustGetCaller(context.Background()) }).To(Panic())
	})

	It("selects the virtual account matching the context tenant when enabled", func() {
		config.G.PlatformAccount = config.PlatformAccountConfig{
			Enabled: true,
			Accounts: []config.PlatformAccountItem{
				{TenantID: "tenant-a", Username: "bkms-a", AccessToken: "token-a"},
				{TenantID: "tenant-b", Username: "bkms-b", AccessToken: "token-b"},
			},
		}
		accountA := auth.NewUser(
			userprofile.Profile{Username: "bkms-a", TenantID: "tenant-a"},
			auth.UserCredential{AccessToken: "token-a"},
		)
		accountB := auth.NewUser(
			userprofile.Profile{Username: "bkms-b", TenantID: "tenant-b"},
			auth.UserCredential{AccessToken: "token-b"},
		)

		gotA, ok := Get(tenantACtx)
		Expect(ok).To(BeTrue())
		Expect(gotA).To(Equal(accountA))
		Expect(MustGetCaller(tenantACtx)).To(Equal(accountA))

		gotB, ok := Get(tenantBCtx)
		Expect(ok).To(BeTrue())
		Expect(gotB).To(Equal(accountB))
		Expect(MustGetCaller(tenantBCtx)).To(Equal(accountB))

		// 无登录用户的后台任务只要 ctx 带租户也能取到该租户的虚拟账号
		caller, err := GetCaller(tenant.WithTenantID(context.Background(), "tenant-b"))
		Expect(err).NotTo(HaveOccurred())
		Expect(caller).To(Equal(accountB))
	})

	It("falls back to the current user for unconfigured tenants or ctx without tenant", func() {
		config.G.PlatformAccount = config.PlatformAccountConfig{
			Enabled: true,
			Accounts: []config.PlatformAccountItem{
				{TenantID: tenant.DefaultTenantID, Username: "bkms-default", AccessToken: "token-default"},
				{TenantID: "tenant-a", Username: "bkms-a", AccessToken: "token-a"},
			},
		}

		// 未配置虚拟账号的租户回退到本人身份
		_, ok := Get(tenantCCtx)
		Expect(ok).To(BeFalse())
		caller, err := GetCaller(tenantCCtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(caller).To(Equal(user))
		Expect(MustGetCaller(tenantCCtx)).To(Equal(user))

		// ctx 缺少租户时不回落到 default 租户的虚拟账号
		_, ok = Get(noTenantUserCtx)
		Expect(ok).To(BeFalse())
		caller, err = GetCaller(noTenantUserCtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(caller).To(Equal(user))

		// 无租户且无用户时报错
		_, err = GetCaller(context.Background())
		Expect(err).To(HaveOccurred())
	})
})
