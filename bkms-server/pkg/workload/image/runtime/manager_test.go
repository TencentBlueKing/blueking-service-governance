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

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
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
		Entry(
			"compares following segments before breaking ties on leading zeros",
			[]string{"1.9", "01.10", "1.09", "1.9-slim"},
			[]string{"01.10", "1.9-slim", "1.9", "1.09"},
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
		listCalls    int
		enqueue      *mockey.Mocker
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
		db, remoteTags, remoteErr, listCalls = testutil.NewDB(GinkgoT()), nil, nil, 0
		mgr = NewManager(db)

		// 统计仓库客户端调用，防止探活和刷新重复拉取
		mockey.Mock((*registry.Client).ListAllTags).
			To(func(_ *registry.Client, _ context.Context, _ string) ([]string, error) {
				listCalls++
				return remoteTags, remoteErr
			}).
			Build()
		enqueue = mockey.Mock(taskq.Enqueue).Return(nil).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		for _, err := range []error{
			testutil.CleanupMetaColl(Meta),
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

		It("lists new image tags in natural descending order and rejects duplicates", func() {
			imageID, repoName := seedImage("3.10.22-slim", "3.15.2-slim", "3.12.16-slim", "latest")

			ordered, err := mgr.ListOrderedTags(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(ordered.Items)).To(Equal([]string{"3.15.2-slim", "3.12.16-slim", "3.10.22-slim", "latest"}))

			_, _, err = mgr.Create(platCtx, ImageTypeRunner, repoName, "dup")
			Expect(stderrors.Is(err, ErrRuntimeImageAlreadyExists)).To(BeTrue())
			Expect(listCalls).To(Equal(1))
		})

		It("rolls back the catalog entry when initial refresh fails", func() {
			// 快照已写入但详情任务入队失败时，不保留未完成初始化的目录
			enqueue.Return(stderrors.New("queue unavailable"))
			remoteTags = []string{"v1"}
			_, _, err := mgr.Create(platCtx, ImageTypeRunner, "docker.io/library/python", "")
			Expect(err).To(MatchError(ContainSubstring("queue unavailable")))
			Expect(mgr.ListWithStatus(platCtx, ImageTypeRunner, "python")).To(BeEmpty())

			// 共享快照可复用，重新创建仍使用归一化名称
			enqueue.Return(nil)
			created, _, err := mgr.Create(platCtx, ImageTypeRunner, "docker.io/library/python", "")
			Expect(err).NotTo(HaveOccurred())
			Expect(created.Image.Name).To(Equal("python"))
			Expect(created.TagCount).To(BeEquivalentTo(1))
			Expect(created.SnapshotStatus).NotTo(BeNil())
			Expect(created.SnapshotStatus.LastRefreshedAt).NotTo(BeNil())
		})
	})

	Context("Delete", func() {
		AfterEach(func() {
			Expect(testutil.CleanupMetaColl(imagebuild.BuildConfigMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(workspace.Meta)).To(Succeed())
		})

		It("groups matching configurations by application and preserves references without app metadata", func() {
			// 不同租户视角查询同一个平台镜像，展示信息只取命中的应用和空间
			imageID, repo := seedImage("v1")
			ws := dbfactory.Workspace(ctx, testutil.NewStore(GinkgoT(), workspace.Meta))
			app := dbfactory.ApplicationWithOpts(ctx, testutil.NewStore(GinkgoT(), bkmsapp.AppMeta),
				&dbfactory.ApplicationOpts{WorkspaceID: ws.ID})
			configs := testutil.NewStore(GinkgoT(), imagebuild.BuildConfigMeta)

			// 同一应用不同版本按应用归并；缺少应用记录时仍要能定位配置
			for _, cfg := range []imagebuild.BuildConfig{
				{AppID: app.ID, Name: "release"},
				{AppID: app.ID, Name: "default"},
				{AppID: app.ID, Name: "old", Deleted: true},
				{AppID: "orphan", Name: "staging"},
			} {
				cfg.CodeRepoBuild = &imagebuild.CodeRepoBuildConfig{
					PlatformBuildConfig: &imagebuild.PlatformBuildConfig{RunnerImage: repo + ":" + cfg.Name},
				}
				Expect(configs.Create(ctx, &cfg)).To(Succeed())
			}

			// 引用列表不是删除凭据，实际提交仍以最新配置为准
			items, err := mgr.ListUsages(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(items).To(ConsistOf(
				ImageUsage{
					WorkspaceID: ws.ID, WorkspaceName: ws.DisplayName, AppID: app.ID,
					AppName: app.Name, ConfigNames: []string{"default", "release"},
				},
				ImageUsage{AppID: "orphan", ConfigNames: []string{"staging"}},
			))
			Expect(mgr.Delete(platCtx, imageID, repo)).To(MatchError(ErrRuntimeImageInUse))
		})

		It("checks the full name and live references across tenants without removing shared snapshots", func() {
			// 同仓库分两种用途登记，确认名称必须完整匹配
			runnerID, repo := seedImage("v1")
			builder, _, err := mgr.Create(platCtx, ImageTypeBuilder, repo, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(mgr.ListUsages(platCtx, runnerID)).To(Equal([]ImageUsage{}))
			Expect(mgr.Delete(platCtx, runnerID, repo+":v1")).To(MatchError(ErrRuntimeImageNameMismatch))

			// 其他租户的非默认配置也能阻止删除，即使引用的 Tag 已经不在快照中
			configs := testutil.NewStore(GinkgoT(), imagebuild.BuildConfigMeta)
			cfg := &imagebuild.BuildConfig{
				AppID: "app", Name: "release",
				CodeRepoBuild: &imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModePlatform,
					PlatformBuildConfig: &imagebuild.PlatformBuildConfig{
						RunnerImage: repo + ":old", BuilderImage: repo + "-other:v1",
					},
				},
			}
			Expect(configs.Create(ctx, cfg)).To(Succeed())
			Expect(mgr.Delete(platCtx, runnerID, repo)).To(MatchError(ErrRuntimeImageInUse))

			// 同名不同类型、同前缀不同仓库均不应误拦，保留 Runner 的本地快照
			Expect(mgr.ListUsages(platCtx, builder.Image.ID)).To(BeEmpty())
			Expect(mgr.Delete(platCtx, builder.Image.ID, repo)).To(Succeed())
			tags, err := mgr.ListOrderedTags(platCtx, runnerID)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(tags.Items)).To(Equal([]string{"v1"}))

			// 软删除后释放引用；旧请求重放不能删除同名新记录
			Expect(configs.Update(ctx, map[string]any{"deleted": true}, store.ByID(cfg.ID))).To(Succeed())
			Expect(mgr.Delete(platCtx, runnerID, repo)).To(Succeed())
			_, _, err = mgr.Create(platCtx, ImageTypeRunner, repo, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(mgr.Delete(platCtx, runnerID, repo)).To(MatchError(ErrRuntimeImageNotFound))
		})

		It("recognizes Docker Hub aliases in legacy platform configs but ignores Dockerfile builds", func() {
			// 创建时目录使用短名，构建配置可能保留带域名的原始引用
			remoteTags = []string{"1.26"}
			img, _, err := mgr.Create(platCtx, ImageTypeBuilder, "golang", "")
			Expect(err).NotTo(HaveOccurred())
			configs := testutil.NewStore(GinkgoT(), imagebuild.BuildConfigMeta)
			cfg := &imagebuild.BuildConfig{
				AppID: "app", Name: "default",
				CodeRepoBuild: &imagebuild.CodeRepoBuildConfig{
					PlatformBuildConfig: &imagebuild.PlatformBuildConfig{
						BuilderImage: "docker.io/library/golang:1.26",
					},
				},
			}
			Expect(configs.Create(ctx, cfg)).To(Succeed())
			Expect(mgr.Delete(platCtx, img.Image.ID, "golang")).To(MatchError(ErrRuntimeImageInUse))

			// 显式切换到 Dockerfile 构建后，历史平台配置不再生效
			cfg.CodeRepoBuild.ImageBuildMode = imagebuild.ImageBuildModeRepositoryDockerfile
			Expect(configs.Update(ctx, cfg, store.ByID(cfg.ID), store.UpdateSelected("codeRepo"))).To(Succeed())
			Expect(mgr.Delete(platCtx, img.Image.ID, "golang")).To(Succeed())
		})
	})

	Context("Sync", func() {
		It("orders all versions numerically before pagination even when older tags arrive later", func() {
			imageID, repoName := seedImage("1.26.1", "1.26.2", "latest")

			// 远端仍列出的删除项不能直接参与排序
			info, err := mgr.snapshots.ResolveRepoKeyForRepository(repoName)
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.UpsertTagSuppression(ctx, db, info.RepoKey, repoName, "deleted")).To(Succeed())

			// 后同步的低版本不能置顶，同一小版本下按数值比较 10 和 9
			remoteTags = []string{"1.25.9", "1.26.1", "1.25.10", "1.26.2", "deleted"}
			syncRes, err := mgr.Sync(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(listCalls).To(Equal(2))
			Expect([]int64{syncRes.AddedTagCnt, syncRes.RemovedTagCnt}).To(Equal([]int64{2, 1}))

			// 平台管理和构建页共享顺序，构建时间不参与比较
			Expect(snapshot.UpdateDetail(ctx, db, info.RepoKey, "1.25.9", &registry.ImageDetail{BuiltAt: time.Now()})).
				To(Succeed())
			afterSync, err := mgr.ListOrderedTags(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(afterSync.Items)).To(Equal([]string{"1.26.2", "1.26.1", "1.25.10", "1.25.9"}))

			// 第二页只回查低版本的详情，仍需恢复数字段降序
			page, err := mgr.ListOrderedTagPage(ctx, imageID, "", 2, 2)
			Expect(err).NotTo(HaveOccurred())
			Expect(page.Total).To(Equal(afterSync.Total))
			Expect(page.Items).To(Equal(afterSync.Items[2:]))
			Expect(page.Items[1].BuiltAt).NotTo(BeNil())
		})

		It("skips the remote call while the shared repository is refreshing", func() {
			imageID, repoName := seedImage("v1", "v2")

			// 同仓库已有刷新请求，新目录可初始化，但手动同步不得再次访问远端
			info, err := mgr.snapshots.ResolveRepoKeyForRepository(repoName)
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.TrySetRefreshing(ctx, db, info.RepoKey)).To(BeTrue())
			remoteTags = []string{"v3", "v4", "v5"}
			created, result, err := mgr.Create(platCtx, ImageTypeBuilder, repoName, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Status).To(Equal(snapshot.RefreshResultRefreshing))
			Expect(created.TagCount).To(BeEquivalentTo(2))
			Expect(created.SnapshotStatus).NotTo(BeNil())
			Expect(created.SnapshotStatus.RefreshStatus).To(Equal(snapshot.RefreshStatusRefreshing))
			Expect(listCalls).To(Equal(2))

			result, err = mgr.Sync(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Status).To(Equal(snapshot.RefreshResultRefreshing))
			Expect(listCalls).To(Equal(2))

			// 同仓库的不同镜像类型共享本地快照
			initial, err := mgr.ListOrderedTags(platCtx, created.Image.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(initial.Items)).To(Equal([]string{"v2", "v1"}))
		})

		It("preserves existing snapshots and order when remote fails or returns empty", func() {
			imageID, repoName := seedImage("3.10.22-slim", "3.15.2-slim")
			before, err := mgr.ListWithStatus(platCtx, ImageTypeRunner, repoName)
			Expect(err).NotTo(HaveOccurred())
			Expect(before).To(HaveLen(1))

			remoteErr = stderrors.New("registry unavailable")
			_, err = mgr.Sync(platCtx, imageID)
			Expect(stderrors.Is(err, ErrRemoteRegistryUnreachable)).To(BeTrue())

			remoteErr, remoteTags = nil, []string{}
			_, err = mgr.Sync(platCtx, imageID)
			Expect(stderrors.Is(err, ErrRemoteRepositoryEmpty)).To(BeTrue())

			stillOrdered, err := mgr.ListOrderedTags(platCtx, imageID)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(stillOrdered.Items)).To(Equal([]string{"3.15.2-slim", "3.10.22-slim"}))

			// 列表能展示本次异常，但上次成功时间不变
			after, err := mgr.ListWithStatus(platCtx, ImageTypeRunner, repoName)
			Expect(err).NotTo(HaveOccurred())
			Expect(after).To(HaveLen(1))
			Expect(after[0].SnapshotStatus.LastError).To(ContainSubstring(ErrRemoteRepositoryEmpty.Error()))
			Expect(after[0].SnapshotStatus.LastRefreshedAt).To(Equal(before[0].SnapshotStatus.LastRefreshedAt))
		})
	})

	Context("ListOrderedTagPage", func() {
		It("filters and paginates in natural descending order and returns empty for out-of-range pages", func() {
			imageID, _ := seedImage("3.15.2-slim", "3.15.3-slim", "3.12.16-slim")

			// 搜索下推后仍按自然降序切页，忽略大小写并按字面量匹配点号
			pageRes, err := mgr.ListOrderedTagPage(ctx, imageID, "3.15", 2, 1)
			Expect(err).NotTo(HaveOccurred())
			Expect(pageRes.Total).To(BeEquivalentTo(2))
			Expect(tagsOf(pageRes.Items)).To(Equal([]string{"3.15.2-slim"}))

			pageRes, err = mgr.ListOrderedTagPage(ctx, imageID, " SLIM ", 1, 2)
			Expect(err).NotTo(HaveOccurred())
			Expect(tagsOf(pageRes.Items)).To(Equal([]string{"3.15.3-slim", "3.15.2-slim"}))

			emptyPage, err := mgr.ListOrderedTagPage(ctx, imageID, "3.15", 3, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(emptyPage.Items).To(BeEmpty())
		})
	})
})
