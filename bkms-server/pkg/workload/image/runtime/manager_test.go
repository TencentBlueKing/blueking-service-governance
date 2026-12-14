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

package runtime

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

var _ = Describe("SortTagsNaturalDesc", func() {
	DescribeTable(
		"sorts tags in natural descending order",
		func(in, want []string) { Expect(SortTagsNaturalDesc(in)).To(Equal(want)) },
		Entry(
			"semver",
			[]string{"3.9.1-slim", "3.10.22-slim", "3.15.2-slim"},
			[]string{"3.15.2-slim", "3.10.22-slim", "3.9.1-slim"},
		),
		Entry(
			"dates",
			[]string{"20260901", "20261123", "2026-9-2", "2026-11-23"},
			[]string{"20261123", "20260901", "2026-11-23", "2026-9-2"},
		),
		Entry(
			"variants",
			[]string{"1.26.4", "1.26.5", "1.26.4-alpine3.24", "1.26.5-alpine3.24"},
			[]string{"1.26.5-alpine3.24", "1.26.5", "1.26.4-alpine3.24", "1.26.4"},
		),
		Entry(
			"text after numeric",
			[]string{"latest", "stable", "3.10.0-slim", "3.12.1-slim"},
			[]string{"3.12.1-slim", "3.10.0-slim", "stable", "latest"},
		),
		Entry(
			"no overflow",
			[]string{"202611240000000000000001", "202611240000000000000010"},
			[]string{"202611240000000000000010", "202611240000000000000001"},
		),
	)
})

var _ = Describe("Manager", func() {
	var (
		ctx, platCtx context.Context
		db           *mongo.Database
		mgr          *Manager
		remoteTags   []string
		remoteErr    error
	)

	tagsOf := func(items []snapshot.Image) []string {
		return lo.Map(items, func(s snapshot.Image, _ int) string { return s.Tag })
	}

	seedImage := func(tags ...string) (string, string) {
		repoName := "mirrors.example.com/bkms/python-" + stringx.Random(6)
		remoteErr, remoteTags = nil, tags
		created, _, err := mgr.Create(platCtx, ImageTypeRunner, repoName, "initial")
		Expect(err).NotTo(HaveOccurred())
		return created.Image.ID, repoName
	}

	BeforeEach(func() {
		ctx = auth.WithMaintenanceUser(testutil.NewDefaultTenantContext())
		// 模拟平台管理中间件注入显式租户作用域约束，验证全局集合访问不报错
		platCtx = store.RequireExplicitTenantScope(tenant.WithTenantID(ctx, "plat-admin-tenant"))
		db, remoteTags, remoteErr = testutil.NewDB(GinkgoT()), nil, nil
		mgr = NewManager(db)
		mockey.Mock((*registry.Client).ListAllTags).
			To(func(_ *registry.Client, _ context.Context, _ string) ([]string, error) {
				return remoteTags, remoteErr
			}).
			Build()
		mockey.Mock(taskq.Enqueue).Return(nil).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		for _, err := range []error{
			testutil.CleanupMetaColl(Meta), testutil.CleanupMetaColl(TagOrderMeta),
			testutil.CleanupMetaColl(snapshot.ImageMeta), testutil.CleanupMetaColl(snapshot.RepoStatusMeta),
			testutil.CleanupMetaColl(snapshot.TagSuppressionMeta),
		} {
			Expect(err).To(Succeed())
		}
	})

	Context("Create", func() {
		It("rejects unreachable or empty remote repository without persisting", func() {
			repoName := "mirrors.example.com/bkms/python-" + stringx.Random(6)

			remoteErr = stderrors.New("dial timeout")
			_, _, err := mgr.Create(platCtx, ImageTypeRunner, repoName, "desc")
			Expect(stderrors.Is(err, ErrRemoteRegistryUnreachable)).To(BeTrue())

			remoteErr, remoteTags = nil, []string{}
			_, _, err = mgr.Create(platCtx, ImageTypeRunner, repoName, "desc")
			Expect(stderrors.Is(err, ErrRemoteRepositoryEmpty)).To(BeTrue())

			Expect(mgr.ListWithStatus(platCtx, ImageTypeRunner, repoName)).To(BeEmpty())
		})

		It("persists image, initializes natural descending tag order, and rejects duplicates", func() {
			imageID, repoName := seedImage("3.10.22-slim", "3.15.2-slim", "3.12.16-slim", "latest")

			ordered, err := mgr.ListOrderedTagPage(platCtx, imageID, "", 0, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(ordered.Items)).To(Equal([]string{"3.15.2-slim", "3.12.16-slim", "3.10.22-slim", "latest"}))

			_, _, err = mgr.Create(platCtx, ImageTypeRunner, repoName, "dup")
			Expect(stderrors.Is(err, ErrRuntimeImageAlreadyExists)).To(BeTrue())
		})
	})

	Context("SaveTagOrder", func() {
		It("rejects tag lists that do not match current snapshots", func() {
			imageID, _ := seedImage("3.10.22-slim", "3.15.2-slim", "3.12.16-slim")

			_, err := mgr.SaveTagOrder(platCtx, imageID, []string{"3.12.16-slim", "3.15.2-slim"}, false)
			Expect(stderrors.Is(err, ErrTagOrderMismatch)).To(BeTrue())

			_, err = mgr.SaveTagOrder(platCtx, imageID, []string{"3.12.16-slim", "3.12.16-slim", "3.15.2-slim"}, false)
			Expect(stderrors.Is(err, ErrTagOrderMismatch)).To(BeTrue())
		})

		It("saves manual order and resets back to natural descending order", func() {
			imageID, _ := seedImage("3.10.22-slim", "3.15.2-slim", "3.12.16-slim")
			manual := []string{"3.12.16-slim", "3.15.2-slim", "3.10.22-slim"}

			saved, err := mgr.SaveTagOrder(platCtx, imageID, manual, false)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(saved.Items)).To(Equal(manual))

			resetRes, err := mgr.SaveTagOrder(platCtx, imageID, nil, true)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(resetRes.Items)).To(Equal([]string{"3.15.2-slim", "3.12.16-slim", "3.10.22-slim"}))
		})
	})

	Context("Sync", func() {
		It("prepends newly added tags in natural descending order and keeps existing relative order", func() {
			imageID, _ := seedImage("3.10.22-slim", "3.15.2-slim", "3.12.16-slim", "latest")
			manual := []string{"3.12.16-slim", "3.15.2-slim", "3.10.22-slim", "latest"}
			_, err := mgr.SaveTagOrder(platCtx, imageID, manual, false)
			Expect(err).NotTo(HaveOccurred())

			// 新增 3.14.11-slim、3.15.3-slim，移除 latest
			remoteTags = []string{"3.10.22-slim", "3.15.2-slim", "3.12.16-slim", "3.14.11-slim", "3.15.3-slim"}
			syncRes, err := mgr.Sync(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect([]int64{syncRes.AddedTagCnt, syncRes.RemovedTagCnt}).To(Equal([]int64{2, 1}))

			afterSync, err := mgr.ListOrderedTagPage(platCtx, imageID, "", 0, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(afterSync.Items)).To(Equal([]string{
				"3.15.3-slim", "3.14.11-slim", "3.12.16-slim", "3.15.2-slim", "3.10.22-slim",
			}))
		})

		It("preserves existing snapshots and order when remote fails or returns empty", func() {
			imageID, _ := seedImage("3.10.22-slim", "3.15.2-slim")

			remoteErr = stderrors.New("registry unavailable")
			_, err := mgr.Sync(platCtx, imageID)
			Expect(stderrors.Is(err, ErrRemoteRegistryUnreachable)).To(BeTrue())

			remoteErr, remoteTags = nil, []string{}
			_, err = mgr.Sync(platCtx, imageID)
			Expect(stderrors.Is(err, ErrRemoteRepositoryEmpty)).To(BeTrue())

			stillOrdered, err := mgr.ListOrderedTagPage(platCtx, imageID, "", 0, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(stillOrdered.Items)).To(Equal([]string{"3.15.2-slim", "3.10.22-slim"}))
		})
	})

	Context("ListOrderedTagPage", func() {
		It("filters and paginates in saved order and returns empty for out-of-range pages", func() {
			imageID, _ := seedImage("3.15.2-slim", "3.15.3-slim", "3.12.16-slim")

			pageRes, err := mgr.ListOrderedTagPage(ctx, imageID, "3.15", 1, 1)
			Expect(err).NotTo(HaveOccurred())
			Expect(pageRes.Total).To(BeEquivalentTo(2))
			Expect(tagsOf(pageRes.Items)).To(Equal([]string{"3.15.3-slim"}))

			emptyPage, err := mgr.ListOrderedTagPage(ctx, imageID, "3.15", 3, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(emptyPage.Items).To(BeEmpty())
		})

		It("falls back to natural descending order when legacy image has no TagOrder record", func() {
			img := &Image{Type: ImageTypeRunner, Name: "mirrors.example.com/bkms/legacy-" + stringx.Random(6)}
			Expect(store.Of(db, Meta).Create(ctx, img)).To(Succeed())

			info, err := snapshot.NewService(db).ResolveRepoKeyForRepository(img.Name)
			Expect(err).NotTo(HaveOccurred())
			Expect(
				snapshot.UpsertTags(ctx, db, info.RepoKey, []string{"3.13.18-slim", "3.15.2-slim", "3.10.22-slim"}),
			).To(Succeed())
			Expect(
				snapshot.UpdateDetail(
					ctx,
					db,
					info.RepoKey,
					"3.13.18-slim",
					&registry.ImageDetail{BuiltAt: time.Now()},
				),
			).To(Succeed())

			pageRes, err := mgr.ListOrderedTagPage(ctx, img.ID, "", 1, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(pageRes.Items)).To(Equal([]string{"3.15.2-slim", "3.13.18-slim", "3.10.22-slim"}))
		})
	})
})
