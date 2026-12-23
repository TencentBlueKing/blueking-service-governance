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
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/crypto"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	bkmsreg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
)

var _ = Describe("ResolveRepoKeyFromConfig", func() {
	It("uses live workspace credentials only for images under the configured registry", func() {
		const repo = "registry.example.com:5000/team/service"
		ctx := testutil.NewDefaultTenantContext()
		service := NewService(nil)
		reg := &bkmsreg.ImageRegistry{
			Registry: "registry.example.com:5000/team", Username: "reader", Password: "old",
		}
		lookup := mockey.Mock(workspace.GetWorkspaceImageRegistry).Return(reg, nil).Build()
		DeferCleanup(lookup.UnPatch)
		app := &bkmsapp.Application{WorkspaceID: "demo"}
		cfg := &build.AppBuildConfig{Image: &build.ImageConfig{Name: repo, UseWorkspaceCredential: true}}

		info, err := service.ResolveRepoKeyFromConfig(ctx, cfg, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.RepoKey).To(Equal(GenerateRepoKey(repo, "reader", "old")))
		Expect(cfg.Image.Username).To(BeEmpty())
		Expect(cfg.Image.Password).To(BeEmpty())

		reg.Password = "new"
		info, err = service.ResolveRepoKeyFromConfig(ctx, cfg, app)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.RepoKey).To(Equal(GenerateRepoKey(repo, "reader", "new")))

		// 同一镜像切到自定义空账密、空间改绑或解绑，均不再复用原凭证。
		anonymous := &RepoKeyInfo{RepoName: repo, RepoKey: GenerateRepoKey(repo, "", "")}
		cfg.Image.UseWorkspaceCredential = false
		Expect(service.ResolveRepoKeyFromConfig(ctx, cfg, app)).To(Equal(anonymous))
		cfg.Image.UseWorkspaceCredential = true
		reg.Registry = "registry.example.com:5000/other"
		Expect(service.ResolveRepoKeyFromConfig(ctx, cfg, app)).To(Equal(anonymous))
		lookup.Return(nil, bkmsreg.ErrImageRegistryNotFound)
		Expect(service.ResolveRepoKeyFromConfig(ctx, cfg, app)).To(Equal(anonymous))

		lookup.Return(nil, context.Canceled)
		_, err = service.ResolveRepoKeyFromConfig(ctx, cfg, app)
		Expect(errors.Is(err, context.Canceled)).To(BeTrue())
	})
})

var _ = Describe("Service", func() {
	officialRegistry := config.BaseImageRegistryConfig{
		Host: "registry.example.com", Username: "reader", Password: "sample",
	}
	var (
		ctx              context.Context
		db               *mongo.Database
		appStore         *bkmsapp.ApplicationStore
		service          *Service
		oldConfig        *config.Config
		testAppID1       string
		testAppID2       string
		testWorkspaceID1 string
		testWorkspaceID2 string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		var err error
		db = testutil.NewDB(GinkgoT())
		DeferCleanup(cleanupSnapshotCollections)

		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		service = NewService(db)

		secret, err := crypto.GenerateKey(32)
		Expect(err).NotTo(HaveOccurred())

		oldConfig = config.G
		config.G = &config.Config{
			Encrypt: config.EncryptConfig{Secret: secret},
		}

		// 生成测试应用 & 工作空间 ID
		testAppID1 = "app-1-" + stringx.Random(12)
		testAppID2 = "app-2-" + stringx.Random(12)
		testWorkspaceID1 = "ws-1-" + stringx.Random(12)
		testWorkspaceID2 = "ws-2-" + stringx.Random(12)

		// 插入测试应用数据
		Expect(appStore.Create(ctx, &bkmsapp.Application{
			ID:          testAppID1,
			Name:        testAppID2,
			WorkspaceID: testWorkspaceID1,
		})).To(Succeed())
		Expect(appStore.Create(ctx, &bkmsapp.Application{
			ID:          testAppID2,
			Name:        testAppID2,
			WorkspaceID: testWorkspaceID2,
		})).To(Succeed())

		// 插入 app-1 的构建配置（外部镜像仓库类型）
		Expect(build.CreateAppBuildConfig(ctx, db, &build.AppBuildConfig{
			AppID: testAppID1,
			Image: &build.ImageConfig{
				Name:     "library/busybox",
				Username: "alice",
				Password: "secret",
			},
		}, "")).To(Succeed())

		// 插入 app-2 的构建配置（代码仓库类型）
		Expect(build.CreateAppBuildConfig(ctx, db, &build.AppBuildConfig{
			AppID:      testAppID2,
			SourceType: build.SourceTypeCodeRepository,
		}, "")).To(Succeed())
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		config.G = oldConfig
	})

	Describe("ResolveRepoKeyForApp", func() {
		It("should resolve external image registry config directly", func() {
			info, err := service.ResolveRepoKeyForApp(ctx, testAppID1)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.RepoName).To(Equal("library/busybox"))
			Expect(info.Username).To(Equal("alice"))
			Expect(info.Password).To(Equal("secret"))
			Expect(info.RepoKey).To(Equal(GenerateRepoKey("library/busybox", "alice", "secret")))
		})

		It("should resolve platform registry config for non-image source", func() {
			mockey.PatchConvey("mock workspace image registry", GinkgoT(), func() {
				mockey.Mock(workspace.GetWorkspaceImageRegistry).To(
					func(_ context.Context, _ *mongo.Database, wsID string) (*bkmsreg.ImageRegistry, error) {
						Expect(wsID).To(Equal(testWorkspaceID2))
						return &bkmsreg.ImageRegistry{
							Registry: "mirrors.tencent.com/bkpaas",
							Username: "bk-user",
							Password: "bk-pass",
						}, nil
					},
				).Build()

				info, err := service.ResolveRepoKeyForApp(ctx, testAppID2)
				Expect(err).NotTo(HaveOccurred())
				Expect(info.RepoName).To(Equal(
					fmt.Sprintf("mirrors.tencent.com/bkpaas/%s", testAppID2),
				))
				Expect(info.Username).To(Equal("bk-user"))
				Expect(info.Password).To(Equal("bk-pass"))
			})
		})
	})

	Describe("ResolveRepoKeyForRepository", func() {
		It("should resolve repository name without credentials", func() {
			info, err := service.ResolveRepoKeyForRepository(" registry.example.com/team/runtime ")
			Expect(err).NotTo(HaveOccurred())
			Expect(info.RepoName).To(Equal("registry.example.com/team/runtime"))
			Expect(info.Username).To(BeEmpty())
			Expect(info.Password).To(BeEmpty())
			Expect(info.RepoKey).To(Equal(GenerateRepoKey("registry.example.com/team/runtime", "", "")))

			// 相似前缀仍走匿名仓库，不能复用官方源的凭据
			config.G.ImageBuild.BaseImageRegistry = officialRegistry
			const other = "registry.example.com.other.example.com/team/runtime"
			info, err = service.ResolveRepoKeyForRepository(other)
			Expect(err).NotTo(HaveOccurred())
			Expect(info).To(Equal(&RepoKeyInfo{RepoName: other, RepoKey: GenerateRepoKey(other, "", "")}))
		})
	})

	Describe("ResolveRepoKeyForWorkspace", func() {
		const imageName = "docker.bkrepo.example.com/demo/repo/my-golang"

		It("should reject blank workspaceID or image name", func() {
			_, err := service.ResolveRepoKeyForWorkspace(ctx, "  ", imageName)
			Expect(err).To(MatchError("workspaceID is required"))

			_, err = service.ResolveRepoKeyForWorkspace(ctx, testWorkspaceID1, "  ")
			Expect(err).To(MatchError("image name is required"))
		})

		It("should resolve workspace registry credentials with the given image name", func() {
			mockey.PatchConvey("mock workspace image registry", GinkgoT(), func() {
				mockey.Mock(workspace.GetWorkspaceImageRegistry).To(
					func(_ context.Context, _ *mongo.Database, wsID string) (*bkmsreg.ImageRegistry, error) {
						Expect(wsID).To(Equal(testWorkspaceID1))
						return &bkmsreg.ImageRegistry{
							Registry: "docker.bkrepo.example.com/demo",
							Username: "ws-user",
							Password: "ws-pass",
						}, nil
					},
				).Build()

				info, err := service.ResolveRepoKeyForWorkspace(ctx, " "+testWorkspaceID1+" ", " "+imageName+" ")
				Expect(err).NotTo(HaveOccurred())
				Expect(info.RepoName).To(Equal(imageName))
				Expect(info.Username).To(Equal("ws-user"))
				Expect(info.Password).To(Equal("ws-pass"))
				Expect(info.RepoKey).To(Equal(GenerateRepoKey(imageName, "ws-user", "ws-pass")))
			})
		})

		It("should wrap workspace registry lookup errors", func() {
			mockey.PatchConvey("mock workspace image registry failure", GinkgoT(), func() {
				mockey.Mock(workspace.GetWorkspaceImageRegistry).Return(
					nil, errors.New("registry missing"),
				).Build()

				_, err := service.ResolveRepoKeyForWorkspace(ctx, testWorkspaceID1, imageName)
				Expect(err).To(MatchError(ContainSubstring("get workspace image registry")))
				Expect(err).To(MatchError(ContainSubstring("registry missing")))
			})
		})
	})

	Describe("RefreshSnapshots", func() {
		It("should refresh snapshots and enqueue detail sync", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				err := UpsertTags(ctx, db, repoKey, []string{"stale"})
				Expect(err).NotTo(HaveOccurred())

				var gotUsername string
				var gotPassword string
				var preparedArgs *ImageDetailSyncArgs
				mockey.Mock(registry.New).To(func(username, password string, insecure bool) *registry.Client {
					gotUsername = username
					gotPassword = password
					Expect(insecure).To(BeTrue())
					return &registry.Client{}
				}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{TagLatest, "v1.0.0"}, nil).Build()
				mockey.Mock(NewImageDetailSyncArgs).
					To(func(repoKey, repoName, username, password string) (*ImageDetailSyncArgs, error) {
						preparedArgs = &ImageDetailSyncArgs{
							RepoKey:           repoKey,
							RepoName:          repoName,
							EncryptedUsername: "encrypted-user",
							EncryptedPassword: "encrypted-pass",
						}
						Expect(username).To(Equal("alice"))
						Expect(password).To(Equal("secret"))
						return preparedArgs, nil
					}).
					Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("success"))
				Expect(result.AddedTagCnt).To(BeEquivalentTo(2))
				Expect(result.RemovedTagCnt).To(BeEquivalentTo(1))
				Expect(gotUsername).To(Equal("alice"))
				Expect(gotPassword).To(Equal("secret"))

				snapshots, total, err := listSnapshots(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(total).To(BeEquivalentTo(2))
				Expect(snapshots).To(HaveLen(2))
				Expect([]string{snapshots[0].Tag, snapshots[1].Tag}).To(ContainElements(TagLatest, "v1.0.0"))

				status, err := GetRepoStatus(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(status.RepoName).To(Equal("library/busybox"))
				Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
				Expect(status.LastRefreshedAt).NotTo(BeNil())
				Expect(status.LastError).To(BeEmpty())

				Expect(preparedArgs).NotTo(BeNil())
				Expect(preparedArgs.RepoKey).To(Equal(repoKey))
				Expect(preparedArgs.RepoName).To(Equal("library/busybox"))
			})
		})

		It("should ignore suppressed new tags and enqueue them for suppression recheck", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				Expect(UpsertTags(ctx, db, repoKey, []string{"stale"})).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "v1.0.0")).To(Succeed())

				var preparedArgs *ImageDetailSyncArgs
				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{"v1.0.0", "v2.0.0"}, nil).Build()
				mockey.Mock(NewImageDetailSyncArgs).
					To(func(repoKey, repoName, username, password string) (*ImageDetailSyncArgs, error) {
						preparedArgs = &ImageDetailSyncArgs{RepoKey: repoKey, RepoName: repoName}
						return preparedArgs, nil
					}).
					Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("success"))
				Expect(result.AddedTagCnt).To(BeEquivalentTo(1))
				Expect(result.RemovedTagCnt).To(BeEquivalentTo(1))

				snapshots, total, err := listSnapshots(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(total).To(BeEquivalentTo(1))
				Expect(
					lo.Map(snapshots, func(item Image, _ int) string { return item.Tag }),
				).To(Equal([]string{"v2.0.0"}))

				suppressions, err := ListSuppressedTags(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(suppressions).To(Equal([]string{"v1.0.0"}))

				Expect(preparedArgs).NotTo(BeNil())
				Expect(preparedArgs.SuppressedTags).To(Equal([]string{"v1.0.0"}))
			})
		})

		It("should recheck a suppressed tag even when its full local snapshot still exists", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				// 删除流程写入 suppression 后删快照失败：完整快照与 suppression 并存，tags/list 仍残留该名字
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				Expect(UpsertTags(ctx, db, repoKey, []string{"v1.0.0"})).To(Succeed())
				Expect(UpdateDetail(ctx, db, repoKey, "v1.0.0", &registry.ImageDetail{
					Tag: "v1.0.0", Digest: "sha256:v1.0.0", BuiltAt: time.Now(),
				})).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "v1.0.0")).To(Succeed())

				var preparedArgs *ImageDetailSyncArgs
				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{"v1.0.0"}, nil).Build()
				mockey.Mock(NewImageDetailSyncArgs).
					To(func(repoKey, repoName, username, password string) (*ImageDetailSyncArgs, error) {
						preparedArgs = &ImageDetailSyncArgs{RepoKey: repoKey, RepoName: repoName}
						return preparedArgs, nil
					}).
					Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				_, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(preparedArgs).NotTo(BeNil())
				Expect(preparedArgs.SuppressedTags).To(Equal([]string{"v1.0.0"}))
			})
		})

		It("should clear stale suppressions and keep only active suppressed ones", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				err := UpsertTags(ctx, db, repoKey, []string{"stale-local"})
				Expect(err).NotTo(HaveOccurred())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "removed-tag")).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "still-suppressed")).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "stale-local")).To(Succeed())

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).
					Return([]string{"still-suppressed", "v1.0.3"}, nil).
					Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.AddedTagCnt).To(BeEquivalentTo(1))
				Expect(result.RemovedTagCnt).To(BeEquivalentTo(1))

				snapshots, total, err := listSnapshots(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(total).To(BeEquivalentTo(1))
				tags := lo.Map(snapshots, func(item Image, _ int) string { return item.Tag })
				Expect(tags).To(ConsistOf("v1.0.3"))

				suppressions, err := ListSuppressedTags(ctx, db, repoKey)
				Expect(err).NotTo(HaveOccurred())
				Expect(suppressions).To(Equal([]string{"still-suppressed"}))
			})
		})

		It("should keep the suppression of a tag that is being deleted concurrently", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				// DeleteImageTag 已写 suppression、尚未删快照时刷新恰好执行：本地快照与 suppression 同时存在
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				Expect(UpsertTags(ctx, db, repoKey, []string{"deleting"})).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "deleting")).To(Succeed())

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{"deleting"}, nil).Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				_, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(ListSuppressedTags(ctx, db, repoKey)).To(Equal([]string{"deleting"}))

				// 删除流程随后删掉快照，下一次刷新不应把残留名字写回
				_, err = store.Of(db, ImageMeta).DeleteMany(ctx, ByRepoTag(repoKey, "deleting"))
				Expect(err).NotTo(HaveOccurred())
				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.AddedTagCnt).To(BeZero())
				Expect(ListAllTags(ctx, db, repoKey)).To(BeEmpty())
			})
		})

		It("should short-circuit when another refresh is in progress", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				err := UpsertRepoStatus(ctx, db, &RepoSnapshotStatus{
					RepoKey:       repoKey,
					RefreshStatus: RefreshStatusRefreshing,
				})
				Expect(err).NotTo(HaveOccurred())
				mockey.Mock(registry.New).To(func(string, string, bool) *registry.Client {
					Fail("registry.New should not be called")
					return &registry.Client{}
				}).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("refreshing"))
			})
		})

		DescribeTable("keeps local tags and resets the refresh status on registry errors", func(
			cause error, authRequired bool,
		) {
			repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
			Expect(UpsertTags(ctx, db, repoKey, []string{"v1"})).To(Succeed())

			mock := mockey.Mock((*registry.Client).ListAllTags).Return(nil, cause).Build()
			DeferCleanup(mock.UnPatch)

			_, err := service.RefreshAppSnapshots(ctx, testAppID1)
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, ErrRepoAuthRequired)).To(Equal(authRequired))
			Expect(ListAllTags(ctx, db, repoKey)).To(Equal([]string{"v1"}))

			status, getErr := GetRepoStatus(ctx, db, repoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastError).To(ContainSubstring("list all tags"))
		},
			Entry("invalid credentials", &transport.Error{StatusCode: http.StatusUnauthorized}, true),
			Entry("pull denied", &transport.Error{StatusCode: http.StatusForbidden}, true),
			Entry("registry unavailable", errors.New("registry unavailable"), false),
		)

		It("should keep suppressions and return ErrRepoNotFound for an unknown repository", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				// mirrors 在仓库内镜像全部删除后，tags/list 返回 404 NAME_UNKNOWN
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				Expect(UpsertTags(ctx, db, repoKey, []string{"v1.0.0"})).To(Succeed())
				Expect(UpsertTagSuppression(ctx, db, repoKey, "library/busybox", "v2.0.0")).To(Succeed())

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return(nil, fmt.Errorf("list tags: %w", &transport.Error{
					StatusCode: http.StatusNotFound,
					Errors:     []transport.Diagnostic{{Code: transport.NameUnknownErrorCode}},
				})).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(result).To(BeNil())
				Expect(errors.Is(err, ErrRepoNotFound)).To(BeTrue())
				Expect(err.Error()).To(ContainSubstring(string(transport.NameUnknownErrorCode)))
				Expect(ListAllTags(ctx, db, repoKey)).To(BeEmpty())
				Expect(ListSuppressedTags(ctx, db, repoKey)).To(Equal([]string{"v2.0.0"}))

				status, getErr := GetRepoStatus(ctx, db, repoKey)
				Expect(getErr).NotTo(HaveOccurred())
				Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
				Expect(status.LastError).To(ContainSubstring(ErrRepoNotFound.Error()))
			})
		})

		It("should not submit detail sync task when no new tags found", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				err := UpsertTags(ctx, db, repoKey, []string{"v1.0.0"})
				Expect(err).NotTo(HaveOccurred())
				// latest 每次都会重新拉取详情，因此只预置一个详情已补全的普通标签
				err = UpdateDetail(ctx, db, repoKey, "v1.0.0", &registry.ImageDetail{BuiltAt: time.Now()})
				Expect(err).NotTo(HaveOccurred())

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{"v1.0.0"}, nil).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("success"))
				Expect(result.AddedTagCnt).To(BeEquivalentTo(0))
				Expect(result.RemovedTagCnt).To(BeEquivalentTo(0))
				Expect(result.Message).To(Equal("Snapshot refresh completed, no tags need detail sync"))
			})
		})

		It("should submit detail sync task for a forced tag that already has details", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				repoKey := GenerateRepoKey("library/busybox", "alice", "secret")
				err := UpsertTags(ctx, db, repoKey, []string{"core-test-01"})
				Expect(err).NotTo(HaveOccurred())
				// 详情已补全，常规查询不会返回它
				err = UpdateDetail(ctx, db, repoKey, "core-test-01", &registry.ImageDetail{
					Tag:     "core-test-01",
					Digest:  "sha256:a376477a",
					BuiltAt: time.Now().Add(-time.Hour),
				})
				Expect(err).NotTo(HaveOccurred())

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{"core-test-01"}, nil).Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				result, err := service.RefreshAppSnapshots(ctx, testAppID1, "core-test-01")
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("success"))
				Expect(result.AddedTagCnt).To(BeEquivalentTo(0))
				Expect(result.Message).To(Equal(
					"Snapshot refresh completed, and the detail sync task has started asynchronously",
				))

				// 标记已落库，即使本次任务被跳过，后续刷新仍会重新拉取该标签
				tags, listErr := ListUnsyncedDetailTags(ctx, db, repoKey)
				Expect(listErr).NotTo(HaveOccurred())
				Expect(tags).To(ContainElement("core-test-01"))
			})
		})
	})

	Describe("RefreshRepositorySnapshots", func() {
		const repoName = "registry.example.com/team/runtime"

		checkRepositorySnapshots := func(cfg config.BaseImageRegistryConfig) {
			mockey.PatchConvey("test", GinkgoT(), func() {
				config.G.ImageBuild.BaseImageRegistry = cfg
				repoKey := GenerateRepoKey(repoName, cfg.Username, cfg.Password)
				err := UpsertTags(ctx, db, repoKey, []string{"stale"})
				Expect(err).NotTo(HaveOccurred())

				var preparedArgs *ImageDetailSyncArgs
				mockey.Mock(registry.New).To(func(username, password string, insecure bool) *registry.Client {
					Expect(username).To(Equal(cfg.Username))
					Expect(password).To(Equal(cfg.Password))
					Expect(insecure).To(BeTrue())
					return &registry.Client{}
				}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{TagLatest, "v1.0.0"}, nil).Build()
				mockey.Mock(NewImageDetailSyncArgs).
					To(func(
						repoKey, repoName, username, password string,
					) (*ImageDetailSyncArgs, error) {
						preparedArgs = &ImageDetailSyncArgs{RepoKey: repoKey, RepoName: repoName}
						Expect(username).To(Equal(cfg.Username))
						Expect(password).To(Equal(cfg.Password))
						return preparedArgs, nil
					}).
					Build()
				mockey.Mock(taskq.Enqueue).Return(nil).Build()

				result, err := service.RefreshRepositorySnapshots(auth.WithMaintenanceUser(ctx), repoName)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Status).To(Equal("success"))
				Expect(result.AddedTagCnt).To(BeEquivalentTo(2))
				Expect(result.RemovedTagCnt).To(BeEquivalentTo(1))

				info, err := service.ResolveRepoKeyForRepository(repoName)
				Expect(err).NotTo(HaveOccurred())
				tags, status, err := service.ListRepositoryTags(ctx, info, "")
				Expect(err).NotTo(HaveOccurred())
				Expect(tags).To(HaveLen(2))
				Expect(tags).To(ContainElements(TagLatest, "v1.0.0"))

				Expect(status.RepoKey).To(Equal(repoKey))
				Expect(status.RepoName).To(Equal(repoName))
				Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
				Expect(status.LastRefreshedAt).NotTo(BeNil())
				Expect(status.LastError).To(BeEmpty())

				Expect(preparedArgs).NotTo(BeNil())
				Expect(preparedArgs.RepoKey).To(Equal(repoKey))
				Expect(preparedArgs.RepoName).To(Equal(repoName))
			})
		}
		DescribeTable("uses consistent registry credentials for refresh, detail sync and lookup",
			checkRepositorySnapshots,
			Entry("anonymous", config.BaseImageRegistryConfig{}),
			Entry("private official registry", officialRegistry),
		)

		It("should keep task enqueue error context", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				mockey.Mock((*registry.Client).ListAllTags).Return([]string{TagLatest}, nil).Build()
				mockey.Mock(NewImageDetailSyncArgs).
					Return(&ImageDetailSyncArgs{RepoKey: GenerateRepoKey(repoName, "", ""), RepoName: repoName}, nil).
					Build()
				mockey.Mock(taskq.Enqueue).Return(errors.New("asynq unavailable")).Build()

				_, err := service.RefreshRepositorySnapshots(auth.WithMaintenanceUser(ctx), repoName)

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("enqueue image detail sync task"))
				Expect(err.Error()).To(ContainSubstring("asynq unavailable"))
			})
		})

		It("resets the authenticated snapshot status when tag listing is canceled", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				config.G.ImageBuild.BaseImageRegistry = officialRegistry
				refreshCtx, cancel := context.WithCancel(ctx)
				defer cancel()

				mockey.Mock(registry.New).Return(&registry.Client{}).Build()
				// 在拿到刷新权、开始请求仓库时再取消，避免数据库耗时导致提前退出
				mockey.Mock((*registry.Client).ListAllTags).To(
					func(_ *registry.Client, rCtx context.Context, _ string) ([]string, error) {
						cancel()
						return nil, rCtx.Err()
					},
				).Build()

				_, err := service.RefreshRepositorySnapshots(refreshCtx, repoName)
				Expect(err).To(MatchError(context.Canceled))

				// 请求取消后仍应回置同一认证仓库的刷新状态
				repoKey := GenerateRepoKey(repoName, "reader", "sample")
				status, getErr := GetRepoStatus(ctx, db, repoKey)
				Expect(getErr).NotTo(HaveOccurred())
				Expect(status).NotTo(BeNil())
				Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
				Expect(status.LastError).NotTo(BeEmpty())
			})
		})
	})

	DescribeTable("shouldTriggerRefresh",
		func(total int64, status *RepoSnapshotStatus, keyword string, staleTTL time.Duration, want bool) {
			Expect(service.shouldTriggerRefresh(total, status, keyword, staleTTL)).To(Equal(want))
		},
		Entry("empty snapshot still initializes when TTL is off",
			int64(0), nil, "", staleTTLDisabled, true),
		Entry("missing status is treated as stale",
			int64(1), nil, "", customImageStaleTTL, true),
		Entry("never-refreshed status is treated as stale",
			int64(1), &RepoSnapshotStatus{}, "", customImageStaleTTL, true),
		Entry("stale snapshot triggers refresh",
			int64(1), &RepoSnapshotStatus{LastRefreshedAt: lo.ToPtr(time.Now().Add(-6 * time.Minute))},
			"", customImageStaleTTL, true),
		Entry("fresh snapshot skips refresh",
			int64(1), &RepoSnapshotStatus{LastRefreshedAt: lo.ToPtr(time.Now().Add(-time.Minute))},
			"", customImageStaleTTL, false),
		Entry("TTL off skips stale refresh",
			int64(1), &RepoSnapshotStatus{LastRefreshedAt: lo.ToPtr(time.Now().Add(-6 * time.Minute))},
			"", staleTTLDisabled, false),
		Entry("keyword miss on a fresh snapshot is not an empty snapshot",
			int64(0), &RepoSnapshotStatus{LastRefreshedAt: lo.ToPtr(time.Now().Add(-time.Minute))},
			"no-such-tag", customImageStaleTTL, false),
		Entry("keyword miss on a stale snapshot still refreshes",
			int64(0), &RepoSnapshotStatus{LastRefreshedAt: lo.ToPtr(time.Now().Add(-6 * time.Minute))},
			"no-such-tag", customImageStaleTTL, true),
		Entry("refreshing status does not start another goroutine",
			int64(0), &RepoSnapshotStatus{RefreshStatus: RefreshStatusRefreshing},
			"", customImageStaleTTL, false),
	)

	Describe("ListWorkspaceSnapshots", func() {
		const imageName = "docker.bkrepo.example.com/demo/repo/my-golang"

		var (
			repoKey      string
			listAllCalls int32
		)

		// mockWorkspaceRegistry 让工作空间口径的 repoKey 与预置快照对上，并统计远程调用次数
		mockWorkspaceRegistry := func() {
			mockey.Mock(workspace.GetWorkspaceImageRegistry).Return(&bkmsreg.ImageRegistry{
				Registry: "docker.bkrepo.example.com/demo/repo",
				Username: "ws-user",
				Password: "ws-pass",
			}, nil).Build()
			mockey.Mock(registry.New).Return(&registry.Client{}).Build()
			mockey.Mock((*registry.Client).ListAllTags).To(
				func(_ *registry.Client, _ context.Context, _ string) ([]string, error) {
					atomic.AddInt32(&listAllCalls, 1)
					return []string{"v1", "v2"}, nil
				},
			).Build()
			mockey.Mock(taskq.Enqueue).Return(nil).Build()
		}

		// seedRepo 预置一条快照与其最后刷新时间
		seedRepo := func(key, name string, lastRefreshedAt time.Time) {
			Expect(UpsertTags(ctx, db, key, []string{"v1"})).To(Succeed())
			Expect(UpsertRepoStatus(ctx, db, &RepoSnapshotStatus{
				RepoKey:         key,
				RepoName:        name,
				RefreshStatus:   RefreshStatusIdle,
				LastRefreshedAt: &lastRefreshedAt,
			})).To(Succeed())
		}

		BeforeEach(func() {
			repoKey = GenerateRepoKey(imageName, "ws-user", "ws-pass")
			atomic.StoreInt32(&listAllCalls, 0)
		})

		It("should refresh only the custom image path when every snapshot is stale", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				mockWorkspaceRegistry()

				staleAt := time.Now().Add(-time.Hour)
				officialRepo := "registry.example.com/team/runtime"
				seedRepo(repoKey, imageName, staleAt)
				seedRepo(GenerateRepoKey(officialRepo, "", ""), officialRepo, staleAt)
				seedRepo(GenerateRepoKey("library/busybox", "alice", "secret"), "library/busybox", staleAt)

				// 本次请求不等后台刷新，因此还看不到远程新增的 v2
				tags, total, status, err := service.ListWorkspaceSnapshots(
					ctx, testWorkspaceID1, imageName, "", 1, 10,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(total).To(BeEquivalentTo(1))
				Expect(tags).To(HaveLen(1))
				Expect(status).NotTo(BeNil())
				Eventually(func() int64 {
					_, refreshed, lErr := listSnapshots(ctx, db, repoKey)
					Expect(lErr).NotTo(HaveOccurred())
					return refreshed
				}, "5s", "50ms").Should(BeEquivalentTo(2))

				// 官方与产物镜像同样陈旧，但未启用 TTL，远端调用数应始终停在自定义镜像那一次
				info, err := service.ResolveRepoKeyForRepository(officialRepo)
				Expect(err).NotTo(HaveOccurred())
				_, _, err = service.ListRepositoryTags(ctx, info, "")
				Expect(err).NotTo(HaveOccurred())
				_, _, _, err = service.ListAppSnapshots(ctx, testAppID1, "", 1, 10)
				Expect(err).NotTo(HaveOccurred())
				Consistently(func() int32 { return atomic.LoadInt32(&listAllCalls) }, "300ms", "50ms").
					Should(BeEquivalentTo(1))

				// 刷新完成后快照已新鲜，关键字未命中不得再当成空快照去拉远端
				_, total, _, err = service.ListWorkspaceSnapshots(
					ctx, testWorkspaceID1, imageName, "no-such-tag", 1, 10,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(total).To(BeZero())
				Consistently(func() int32 { return atomic.LoadInt32(&listAllCalls) }, "300ms", "50ms").
					Should(BeEquivalentTo(1))
			})
		})
	})
})
