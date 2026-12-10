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

package userprofile_test

import (
	"context"
	"errors"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/go-playground/validator/v10"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("UserProfile Store", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		profiles *userprofile.Store
		username string
	)

	BeforeEach(func() {
		// 认证链路查询时尚未确定租户，刻意使用不带租户的裸 context 验证 Upsert / GetByUsername 不依赖 ctx 租户
		ctx = context.Background()
		db = testutil.NewDB(GinkgoT())
		profiles = testutil.NewStore(GinkgoT(), userprofile.Meta)
		username = "user-" + stringx.Random(6)
	})

	AfterEach(func() {
		_ = profiles.DeleteIfExists(ctx, userprofile.ByUsername(username), store.TenantAll())
	})

	It("upserts with generated ObjectID and returns persisted profile", func() {
		saved, err := userprofile.Upsert(ctx, db, "tenant-a", username, "Asia/Tokyo")
		Expect(err).NotTo(HaveOccurred())
		Expect(saved.ID).NotTo(BeZero())
		Expect(saved.Username).To(Equal(username))
		Expect(saved.TenantID).To(Equal("tenant-a"))
		Expect(saved.TimeZone).To(Equal("Asia/Tokyo"))

		got, err := userprofile.GetByUsername(ctx, db, username)
		Expect(err).NotTo(HaveOccurred())
		Expect(got.ID).To(Equal(saved.ID))
		Expect(got.TenantID).To(Equal("tenant-a"))
	})

	It("preserves _id and existing time zone when subsequent upsert omits time zone", func() {
		first, err := userprofile.Upsert(ctx, db, "tenant-a", username, "Asia/Shanghai")
		Expect(err).NotTo(HaveOccurred())

		updated, err := userprofile.Upsert(ctx, db, "tenant-a", username, "UTC")
		Expect(err).NotTo(HaveOccurred())
		Expect(updated.ID).To(Equal(first.ID))
		Expect(updated.TimeZone).To(Equal("UTC"))

		preserved, err := userprofile.Upsert(ctx, db, "tenant-a", username, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(preserved.ID).To(Equal(first.ID))
		Expect(preserved.TimeZone).To(Equal("UTC"))
	})

	It("supports default tenant in single-tenant mode", func() {
		saved, err := userprofile.Upsert(ctx, db, tenant.DefaultTenantID, username, "Asia/Shanghai")
		Expect(err).NotTo(HaveOccurred())
		Expect(saved.TenantID).To(Equal(tenant.DefaultTenantID))
		Expect(saved.TimeZone).To(Equal("Asia/Shanghai"))
	})

	It("rejects binding an existing username to a different tenant via unique username index", func() {
		_, err := userprofile.Upsert(ctx, db, "tenant-a", username, "")
		Expect(err).NotTo(HaveOccurred())

		_, err = userprofile.Upsert(ctx, db, "tenant-b", username, "")
		Expect(errors.Is(err, store.ErrDuplicate)).To(BeTrue())
	})

	Context("Sync", func() {
		It("skips database write and preserves updatedAt when tenant and time zone are unchanged", func() {
			first, err := userprofile.Sync(ctx, db, "tenant-a", username, "Asia/Shanghai")
			Expect(err).NotTo(HaveOccurred())

			// MongoDB BSON 时间戳精度为毫秒，等待超过 1ms 以验证未发生写库刷新 updatedAt
			time.Sleep(10 * time.Millisecond)

			unchanged, err := userprofile.Sync(ctx, db, "tenant-a", username, "Asia/Shanghai")
			Expect(err).NotTo(HaveOccurred())
			Expect(unchanged.ID).To(Equal(first.ID))
			Expect(unchanged.UpdatedAt).To(Equal(first.UpdatedAt))

			omittedTZ, err := userprofile.Sync(ctx, db, "tenant-a", username, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(omittedTZ.UpdatedAt).To(Equal(first.UpdatedAt))
			Expect(omittedTZ.TimeZone).To(Equal("Asia/Shanghai"))

			changed, err := userprofile.Sync(ctx, db, "tenant-a", username, "Asia/Tokyo")
			Expect(err).NotTo(HaveOccurred())
			Expect(changed.ID).To(Equal(first.ID))
			Expect(changed.TimeZone).To(Equal("Asia/Tokyo"))
			Expect(changed.UpdatedAt).To(BeTemporally(">", first.UpdatedAt))
		})

		It("returns ErrUsernameBoundToOtherTenant when username already belongs to another tenant", func() {
			_, err := userprofile.Sync(ctx, db, "tenant-a", username, "")
			Expect(err).NotTo(HaveOccurred())

			_, err = userprofile.Sync(ctx, db, "tenant-b", username, "")
			Expect(errors.Is(err, userprofile.ErrUsernameBoundToOtherTenant)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("belongs to tenant tenant-a"))
			Expect(err.Error()).To(ContainSubstring("cannot bind to tenant tenant-b"))
		})

		It("requires non-empty tenant id", func() {
			_, err := userprofile.Sync(ctx, db, "", username, "")
			Expect(errors.Is(err, store.ErrTenantIDRequired)).To(BeTrue())
		})
	})

	It("returns store.ErrNotFound when username has not been recorded", func() {
		_, err := userprofile.GetByUsername(ctx, db, "missing-"+username)
		Expect(errors.Is(err, store.ErrNotFound)).To(BeTrue())
	})

	It("validates required model fields via validator and requires tenant id", func() {
		_, err := userprofile.Upsert(ctx, db, "tenant-a", "", "")
		Expect(err).To(MatchError(ContainSubstring("user profile validation failed")))
		var validationErrs validator.ValidationErrors
		Expect(errors.As(err, &validationErrs)).To(BeTrue())

		err = profiles.Create(ctx, &userprofile.Profile{}, store.TenantOf("tenant-a"))
		Expect(errors.As(err, &validationErrs)).To(BeTrue())

		_, err = userprofile.Upsert(ctx, db, "", username, "")
		Expect(errors.Is(err, store.ErrTenantIDRequired)).To(BeTrue())
	})
})
