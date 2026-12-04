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

package auth

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
)

var _ = Describe("Auth context", func() {
	Describe("WithUser, NewUserByID and GetProfile", func() {
		It("stores authenticated user constructed via NewUserByID", func() {
			plainCtx := WithUser(context.Background(), NewUserByID("bob"))
			plainUser, err := GetUser(plainCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(plainUser.ID).To(Equal("bob"))
			Expect(plainUser.Cred.IsEmpty()).To(BeTrue())

			ctx := WithUser(context.Background(), NewUserByID("alice", UserCredential{AccessToken: "token"}))

			user, err := GetUser(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(user.ID).To(Equal("alice"))
			Expect(user.Cred.AccessToken).To(Equal("token"))

			profile, err := GetProfile(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(profile.Username).To(Equal("alice"))

			Expect(func() {
				NewUserByID("alice", UserCredential{AccessToken: "t1"}, UserCredential{AccessToken: "t2"})
			}).To(Panic())
		})

		It("stores and retrieves full Profile via WithProfile / MustGetProfile", func() {
			ctx := WithProfile(context.Background(), userprofile.Profile{
				Username: "bob",
				TenantID: "tenant-a",
				TimeZone: "Asia/Tokyo",
			})

			profile := MustGetProfile(ctx)
			Expect(profile.Username).To(Equal("bob"))
			Expect(profile.TenantID).To(Equal("tenant-a"))
			Expect(profile.TimeZone).To(Equal("Asia/Tokyo"))
			Expect(MustGetUser(ctx).ID).To(Equal("bob"))
		})
	})

	Describe("WithMaintenanceUser", func() {
		It("should store the maintenance user in context", func() {
			ctx := WithMaintenanceUser(context.Background())

			user, err := GetUser(ctx)

			Expect(err).NotTo(HaveOccurred())
			Expect(user.ID).To(Equal(MaintenanceUserID))
			Expect(MustGetProfile(ctx).Username).To(Equal(MaintenanceUserID))
			Expect(user.Cred.IsEmpty()).To(BeTrue())
		})
	})
})
