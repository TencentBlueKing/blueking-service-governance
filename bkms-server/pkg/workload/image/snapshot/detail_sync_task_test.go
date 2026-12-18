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

package snapshot

import (
	"context"
	"errors"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("DetailSyncTask", func() {
	// 运维命令（如 upsert-runtime-image）的 ctx 只有维护用户、没有租户，也要能投递
	It("enqueues without a tenant in ctx", func() {
		ctx := auth.WithMaintenanceUser(context.Background())
		err := taskq.Enqueue(
			ctx,
			DetailSyncTask.NewTask(ImageDetailSyncArgs{RepoKey: "repo-1", RepoName: "example/app"}),
		)

		// 本套件不初始化 taskq client：越过租户校验后才会走到 client 判空
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).NotTo(ContainSubstring("tenant id not found"))
		Expect(err.Error()).To(ContainSubstring("client not initialized"))
	})
})

var _ = Describe("DetailSyncManager Handle", func() {
	var (
		ctx context.Context
		mgr *DetailSyncManager
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		mgr = NewDetailSyncManager(testutil.NewDB(GinkgoT()))
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("stops retry when the database is not initialized", func() {
		err := NewDetailSyncManager(nil).Handle(ctx, ImageDetailSyncArgs{RepoKey: "repo-1", RepoName: "example/app"})
		Expect(errors.Is(err, taskq.ErrStopRetry)).To(BeTrue())
	})

	It("stops retry when credential decrypt fails", func() {
		err := mgr.Handle(ctx, ImageDetailSyncArgs{
			RepoKey:           "repo-1",
			RepoName:          "example/app",
			EncryptedUsername: "not-a-valid-cipher",
		})
		Expect(err).To(HaveOccurred())
		Expect(errors.Is(err, taskq.ErrStopRetry)).To(BeTrue())
	})

	It("returns nil when SyncDetails succeeds", func() {
		mockey.Mock((*DetailSyncer).SyncDetails).Return(nil).Build()
		err := mgr.Handle(ctx, ImageDetailSyncArgs{RepoKey: "repo-1", RepoName: "example/app"})
		Expect(err).NotTo(HaveOccurred())
	})

	It("returns SyncDetails error for asynq retry", func() {
		mockey.Mock((*DetailSyncer).SyncDetails).Return(errors.New("store down")).Build()
		err := mgr.Handle(ctx, ImageDetailSyncArgs{RepoKey: "repo-1", RepoName: "example/app"})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("detail sync for repo-1 failed"))
		Expect(err.Error()).To(ContainSubstring("store down"))
		Expect(errors.Is(err, taskq.ErrStopRetry)).To(BeFalse())
	})

	It("stops retry when app detail sync args omit tenantID", func() {
		err := mgr.Handle(context.Background(), ImageDetailSyncArgs{
			RepoKey: "repo-1", RepoName: "example/app", AppID: "app-1",
		})
		Expect(errors.Is(err, taskq.ErrStopRetry)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("requires tenantID"))
	})

	It("restores tenant from args when ctx has no tenant (Global task path)", func() {
		mockey.Mock((*DetailSyncer).SyncDetails).To(
			func(_ *DetailSyncer, syncCtx context.Context, _ *RepoKeyInfo, appID string, _ []string) error {
				tid, ok := tenant.GetTenantID(syncCtx)
				Expect(ok).To(BeTrue())
				Expect(tid).To(Equal(tenant.DefaultTenantID))
				Expect(appID).To(Equal("app-1"))
				return nil
			},
		).Build()

		err := mgr.Handle(context.Background(), ImageDetailSyncArgs{
			RepoKey: "repo-1", RepoName: "example/app",
			AppID: "app-1", TenantID: tenant.DefaultTenantID,
		})
		Expect(err).NotTo(HaveOccurred())
	})
})
