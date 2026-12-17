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
	"fmt"
	"net/http"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("DetailSyncer", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		syncer *DetailSyncer
		info   *RepoKeyInfo
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		DeferCleanup(cleanupSnapshotCollections)

		syncer = NewDetailSyncer(db)
		info = &RepoKeyInfo{
			RepoKey:  "repo-key-%s" + stringx.Random(24),
			RepoName: "fixture/sample",
			Username: "user",
			Password: "pass",
		}
		mockey.Mock(registry.New).To(func(username, password string, insecure bool) *registry.Client {
			Expect(username).To(Equal("user"))
			Expect(password).To(Equal("pass"))
			Expect(insecure).To(BeTrue())
			return &registry.Client{}
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	Describe("SyncDetails", func() {
		It("should sync details and converge status on success", func() {
			err := UpsertTags(ctx, db, info.RepoKey, []string{
				TagLatest,
				"v1.0.0",
				"v1.1.0",
			})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, repoName, tag string) (registry.ImageDetail, error) {
					Expect(repoName).To(Equal(info.RepoName))
					builtAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  fmt.Sprintf("sha256:%s", tag),
						Size:    int64(len(tag)),
						BuiltAt: builtAt,
					}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			snapshots, total, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(total).To(BeEquivalentTo(3))
			Expect(snapshots).To(HaveLen(3))

			snapshotsByTag := make(map[string]Image, len(snapshots))
			for _, snapshot := range snapshots {
				snapshotsByTag[snapshot.Tag] = snapshot
			}
			Expect(snapshotsByTag).To(HaveKey(TagLatest))
			Expect(snapshotsByTag).To(HaveKey("v1.0.0"))
			Expect(snapshotsByTag).To(HaveKey("v1.1.0"))
			for tag, snapshot := range snapshotsByTag {
				Expect(snapshot.Digest).To(Equal(fmt.Sprintf("sha256:%s", tag)))
				Expect(snapshot.BuiltAt).NotTo(BeNil())
				Expect(snapshot.Size).To(Equal(int64(len(tag))))
			}

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastDetailSyncedAt).NotTo(BeNil())
			Expect(status.LastError).To(BeEmpty())
		})

		It("should set buildConfigID from the latest succeeded build record with the same tag and digest", func() {
			appID := "app-" + stringx.Random(8)
			olderBuildConfigID := bson.NewObjectID()
			latestBuildConfigID := bson.NewObjectID()
			Expect(UpsertTags(ctx, db, info.RepoKey, []string{"v1.0.0"})).To(Succeed())

			records := store.Of(db, build.RecordMeta)
			Expect(records.Create(ctx, &build.Record{
				AppID:         appID,
				BuildID:       "build-old-" + stringx.Random(8),
				Status:        build.StatusSuccess,
				Params:        map[string]string{pipelineparam.ImageTag: "v1.0.0"},
				ImageDigest:   "sha256:matched",
				BuildConfigID: &olderBuildConfigID,
				EndedAt:       time.Now().Add(-2 * time.Minute),
			})).To(Succeed())
			Expect(records.Create(ctx, &build.Record{
				AppID:         appID,
				BuildID:       "build-new-" + stringx.Random(8),
				Status:        build.StatusSuccess,
				Params:        map[string]string{pipelineparam.ImageTag: "v1.0.0"},
				ImageDigest:   "sha256:matched",
				BuildConfigID: &latestBuildConfigID,
				EndedAt:       time.Now().Add(-time.Minute),
			})).To(Succeed())
			Expect(records.Create(ctx, &build.Record{
				AppID:         appID,
				BuildID:       "build-miss-" + stringx.Random(8),
				Status:        build.StatusSuccess,
				Params:        map[string]string{pipelineparam.ImageTag: "v1.0.0"},
				ImageDigest:   "sha256:other",
				BuildConfigID: lo.ToPtr(bson.NewObjectID()),
				EndedAt:       time.Now(),
			})).To(Succeed())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					Expect(tag).To(Equal("v1.0.0"))
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  "sha256:matched",
						BuiltAt: time.Now(),
					}, nil
				}).
				Build()

			Expect(syncer.SyncDetails(ctx, info, appID, nil)).To(Succeed())

			snapshot, err := store.Of(db, ImageMeta).Get(ctx, ByRepoTag(info.RepoKey, "v1.0.0"))
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.BuildConfigID).NotTo(BeNil())
			Expect(*snapshot.BuildConfigID).To(Equal(latestBuildConfigID))
		})

		It("should clear buildConfigID when no succeeded build record matches the app image digest", func() {
			appID := "app-" + stringx.Random(8)
			staleBuildConfigID := bson.NewObjectID()
			Expect(UpsertTags(ctx, db, info.RepoKey, []string{"v1.0.0"})).To(Succeed())
			Expect(store.Of(db, ImageMeta).Update(
				ctx,
				&Image{BuildConfigID: &staleBuildConfigID},
				store.UpdateSelected("buildConfigID"),
				ByRepoTag(info.RepoKey, "v1.0.0"),
			)).To(Succeed())

			Expect(store.Of(db, build.RecordMeta).Create(ctx, &build.Record{
				AppID:         appID,
				BuildID:       "build-miss-" + stringx.Random(8),
				Status:        build.StatusSuccess,
				Params:        map[string]string{pipelineparam.ImageTag: "v1.0.0"},
				ImageDigest:   "sha256:other",
				BuildConfigID: lo.ToPtr(bson.NewObjectID()),
				EndedAt:       time.Now(),
			})).To(Succeed())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					Expect(tag).To(Equal("v1.0.0"))
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  "sha256:no-match",
						BuiltAt: time.Now(),
					}, nil
				}).
				Build()

			Expect(syncer.SyncDetails(ctx, info, appID, nil)).To(Succeed())

			snapshot, err := store.Of(db, ImageMeta).Get(ctx, ByRepoTag(info.RepoKey, "v1.0.0"))
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.BuildConfigID).To(BeNil())
		})

		It("should restore suppressed tags whose manifest exists again", func() {
			Expect(UpsertTagSuppression(ctx, db, info.RepoKey, info.RepoName, "v1.0.0")).To(Succeed())

			mockey.Mock((*registry.Client).HeadManifest).Return(nil).Build()
			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					Expect(tag).To(Equal("v1.0.0"))
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  "sha256:v1.0.0",
						Size:    64,
						BuiltAt: time.Now(),
					}, nil
				}).
				Build()

			err := syncer.SyncDetails(ctx, info, "", []string{"v1.0.0"})
			Expect(err).NotTo(HaveOccurred())

			suppressions, err := ListSuppressedTags(ctx, db, info.RepoKey)
			Expect(err).NotTo(HaveOccurred())
			Expect(suppressions).To(BeEmpty())

			snapshots, total, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(total).To(BeEquivalentTo(1))
			Expect(snapshots).To(HaveLen(1))
			Expect(snapshots[0].Tag).To(Equal("v1.0.0"))
			Expect(snapshots[0].Digest).To(Equal("sha256:v1.0.0"))
		})

		It("should drop the leftover snapshot of a suppressed tag whose manifest is still gone", func() {
			// 删除流程写入 suppression 后删快照失败：完整快照与 suppression 并存
			Expect(UpsertTags(ctx, db, info.RepoKey, []string{"v1.0.0"})).To(Succeed())
			Expect(UpdateDetail(ctx, db, info.RepoKey, "v1.0.0", &registry.ImageDetail{
				Tag: "v1.0.0", Digest: "sha256:v1.0.0", BuiltAt: time.Now(),
			})).To(Succeed())
			Expect(UpsertTagSuppression(ctx, db, info.RepoKey, info.RepoName, "v1.0.0")).To(Succeed())

			mockey.Mock((*registry.Client).HeadManifest).Return(
				errors.Wrap(&transport.Error{StatusCode: http.StatusNotFound}, "head manifest"),
			).Build()
			mockey.Mock((*registry.Client).GetTagDetail).To(
				func(*registry.Client, context.Context, string, string) (registry.ImageDetail, error) {
					Fail("detail of a suppressed tag should not be fetched")
					return registry.ImageDetail{}, nil
				},
			).Build()

			Expect(syncer.SyncDetails(ctx, info, "", []string{"v1.0.0"})).To(Succeed())

			Expect(ListAllTags(ctx, db, info.RepoKey)).To(BeEmpty())
			Expect(ListSuppressedTags(ctx, db, info.RepoKey)).To(Equal([]string{"v1.0.0"}))
			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastError).To(BeEmpty())
		})

		It("should request retry when rechecking a suppressed tag fails transiently", func() {
			Expect(UpsertTagSuppression(ctx, db, info.RepoKey, info.RepoName, "v1.0.0")).To(Succeed())

			headErr := error(&transport.Error{StatusCode: http.StatusBadGateway})
			mockey.Mock((*registry.Client).HeadManifest).To(
				func(*registry.Client, context.Context, string, string) error { return headErr },
			).Build()
			mockey.Mock((*registry.Client).GetTagDetail).Return(registry.ImageDetail{
				Tag: "v1.0.0", Digest: "sha256:v1.0.0", BuiltAt: time.Now(),
			}, nil).Build()

			err := syncer.SyncDetails(ctx, info, "", []string{"v1.0.0"})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("restore suppressed tags"))

			Expect(ListSuppressedTags(ctx, db, info.RepoKey)).To(Equal([]string{"v1.0.0"}))
			Expect(ListAllTags(ctx, db, info.RepoKey)).To(BeEmpty())
			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))

			// asynq 重试时 registry 已恢复，tag 应被恢复
			headErr = nil
			Expect(syncer.SyncDetails(ctx, info, "", []string{"v1.0.0"})).To(Succeed())
			Expect(ListSuppressedTags(ctx, db, info.RepoKey)).To(BeEmpty())
			Expect(ListAllTags(ctx, db, info.RepoKey)).To(Equal([]string{"v1.0.0"}))
		})

		It("should keep syncing remaining tags when one detail request fails", func() {
			err := UpsertTags(ctx, db, info.RepoKey, []string{
				"v1.0.0",
				"v1.1.0",
				"v2.0.0",
			})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					if tag == "v1.1.0" {
						return registry.ImageDetail{}, errors.Errorf("detail lookup failed")
					}
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  fmt.Sprintf("sha256:%s", tag),
						Size:    128,
						BuiltAt: time.Now(),
					}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			snapshots, total, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(total).To(BeEquivalentTo(3))
			Expect(snapshots).To(HaveLen(3))

			snapshotsByTag := make(map[string]Image, len(snapshots))
			for _, snapshot := range snapshots {
				snapshotsByTag[snapshot.Tag] = snapshot
			}
			Expect(snapshotsByTag["v1.0.0"].Digest).To(Equal("sha256:v1.0.0"))
			Expect(snapshotsByTag["v1.0.0"].BuiltAt).NotTo(BeNil())
			Expect(snapshotsByTag["v2.0.0"].Digest).To(Equal("sha256:v2.0.0"))
			Expect(snapshotsByTag["v2.0.0"].BuiltAt).NotTo(BeNil())
			Expect(snapshotsByTag["v1.1.0"].Digest).To(BeEmpty())
			Expect(snapshotsByTag["v1.1.0"].BuiltAt).To(BeNil())

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastError).To(ContainSubstring("get detail for v1.1.0"))
		})

		It("should drop the snapshot when the remote manifest is gone", func() {
			err := UpsertTags(ctx, db, info.RepoKey, []string{"v1.0.2", "v1.0.3"})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					if tag == "v1.0.2" {
						return registry.ImageDetail{}, errors.Wrap(
							&transport.Error{StatusCode: http.StatusNotFound},
							"get manifest",
						)
					}
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  fmt.Sprintf("sha256:%s", tag),
						Size:    64,
						BuiltAt: time.Now(),
					}, nil
				}).
				Build()
			mockey.Mock((*registry.Client).HeadManifest).To(
				func(_ *registry.Client, _ context.Context, _, tag string) error {
					Expect(tag).To(Equal("v1.0.2"))
					return errors.Wrap(&transport.Error{StatusCode: http.StatusNotFound}, "head manifest")
				},
			).Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			snapshots, total, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(total).To(BeEquivalentTo(1))
			Expect(snapshots).To(HaveLen(1))
			Expect(snapshots[0].Tag).To(Equal("v1.0.3"))
			Expect(snapshots[0].Digest).To(Equal("sha256:v1.0.3"))

			suppressedTags, listSuppressionErr := ListSuppressedTags(ctx, db, info.RepoKey)
			Expect(listSuppressionErr).NotTo(HaveOccurred())
			Expect(suppressedTags).To(Equal([]string{"v1.0.2"}))

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastError).To(BeEmpty())
		})

		It("should keep the snapshot when a later detail request returns 404", func() {
			err := UpsertTags(ctx, db, info.RepoKey, []string{"v1.0.2"})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(*registry.Client, context.Context, string, string) (registry.ImageDetail, error) {
					return registry.ImageDetail{}, errors.Wrap(
						&transport.Error{StatusCode: http.StatusNotFound},
						"get image config file",
					)
				}).
				Build()
			mockey.Mock((*registry.Client).HeadManifest).Return(nil).Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			snapshots, total, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(total).To(BeEquivalentTo(1))
			Expect(snapshots).To(HaveLen(1))
			Expect(snapshots[0].Tag).To(Equal("v1.0.2"))
			Expect(snapshots[0].Digest).To(BeEmpty())

			suppressedTags, listSuppressionErr := ListSuppressedTags(ctx, db, info.RepoKey)
			Expect(listSuppressionErr).NotTo(HaveOccurred())
			Expect(suppressedTags).To(BeEmpty())

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.LastError).To(ContainSubstring("get detail for v1.0.2"))
			Expect(status.LastError).To(ContainSubstring("get image config file"))
		})

		It("should finish cleanly when there is no tag to sync", func() {
			// UpsertTags 不会写入 builtAt，需要额外调用 UpdateDetail 设置详情
			err := UpsertTags(ctx, db, info.RepoKey, []string{
				"v0.9.0",
			})
			Expect(err).NotTo(HaveOccurred())
			builtAt := time.Now().Add(-time.Hour)
			err = UpdateDetail(ctx, db, info.RepoKey, "v0.9.0", &registry.ImageDetail{
				Tag:     "v0.9.0",
				Digest:  "sha256:v0.9.0",
				Size:    64,
				BuiltAt: builtAt,
			})
			Expect(err).NotTo(HaveOccurred())
			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(*registry.Client, context.Context, string, string) (registry.ImageDetail, error) {
					Fail("GetTagDetail should not be called")
					return registry.ImageDetail{}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastDetailSyncedAt).NotTo(BeNil())
			Expect(status.LastError).To(BeEmpty())
		})

		It("should re-fetch pending tags and keep stale details on lookup failure", func() {
			err := UpsertTags(ctx, db, info.RepoKey, []string{
				"core-test-01",
				"core-test-02",
			})
			Expect(err).NotTo(HaveOccurred())
			staleBuiltAt := time.Date(2026, 4, 13, 14, 32, 31, 0, time.UTC)
			err = UpdateDetail(ctx, db, info.RepoKey, "core-test-01", &registry.ImageDetail{
				Tag:     "core-test-01",
				Digest:  "sha256:a376477a",
				Size:    317,
				BuiltAt: staleBuiltAt,
			})
			Expect(err).NotTo(HaveOccurred())
			err = UpdateDetail(ctx, db, info.RepoKey, "core-test-02", &registry.ImageDetail{
				Tag:     "core-test-02",
				Digest:  "sha256:old02",
				Size:    128,
				BuiltAt: staleBuiltAt,
			})
			Expect(err).NotTo(HaveOccurred())

			// 两个标签详情均已补全，只有被标记为待刷新才会重新拉取
			err = MarkDetailSyncPending(ctx, db, info.RepoKey, []string{"core-test-01", "core-test-02"})
			Expect(err).NotTo(HaveOccurred())

			freshBuiltAt := time.Date(2026, 4, 23, 11, 52, 14, 0, time.UTC)
			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(_ *registry.Client, _ context.Context, _, tag string) (registry.ImageDetail, error) {
					if tag == "core-test-02" {
						return registry.ImageDetail{}, errors.Errorf("registry unreachable")
					}
					return registry.ImageDetail{
						Tag:     tag,
						Digest:  "sha256:9f3c21be",
						Size:    512,
						BuiltAt: freshBuiltAt,
					}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			snapshots, _, listErr := listSnapshots(ctx, db, info.RepoKey)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(snapshots).To(HaveLen(2))
			snapshotsByTag := make(map[string]Image, len(snapshots))
			for _, snapshot := range snapshots {
				snapshotsByTag[snapshot.Tag] = snapshot
			}
			Expect(snapshotsByTag["core-test-01"].Digest).To(Equal("sha256:9f3c21be"))
			Expect(snapshotsByTag["core-test-01"].Size).To(Equal(int64(512)))
			Expect(snapshotsByTag["core-test-01"].BuiltAt.UTC()).To(Equal(freshBuiltAt))
			Expect(snapshotsByTag["core-test-02"].Digest).To(Equal("sha256:old02"))
			Expect(snapshotsByTag["core-test-02"].Size).To(Equal(int64(128)))
			Expect(snapshotsByTag["core-test-02"].BuiltAt.UTC()).To(Equal(staleBuiltAt))
			// 成功的标签清除待刷新标记；失败的保留，等待后续刷新重试
			Expect(snapshotsByTag["core-test-01"].DetailSyncPending).To(BeFalse())
			Expect(snapshotsByTag["core-test-02"].DetailSyncPending).To(BeTrue())

			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusIdle))
			Expect(status.LastError).To(ContainSubstring("get detail for core-test-02"))
		})

		It("should skip sync when status is refreshing", func() {
			// 先将状态设为 refreshing
			err := UpsertRepoStatus(ctx, db, &RepoSnapshotStatus{
				RepoKey:       info.RepoKey,
				RefreshStatus: RefreshStatusRefreshing,
			})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(*registry.Client, context.Context, string, string) (registry.ImageDetail, error) {
					Fail("GetTagDetail should not be called")
					return registry.ImageDetail{}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			// 状态不应被修改，仍为 refreshing
			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status).NotTo(BeNil())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusRefreshing))
		})

		It("should skip sync when status is detail_syncing", func() {
			// 先将状态设为 detail_syncing
			err := UpsertRepoStatus(ctx, db, &RepoSnapshotStatus{
				RepoKey:       info.RepoKey,
				RefreshStatus: RefreshStatusDetailSyncing,
			})
			Expect(err).NotTo(HaveOccurred())

			mockey.Mock((*registry.Client).GetTagDetail).
				To(func(*registry.Client, context.Context, string, string) (registry.ImageDetail, error) {
					Fail("GetTagDetail should not be called")
					return registry.ImageDetail{}, nil
				}).
				Build()

			err = syncer.SyncDetails(ctx, info, "", nil)
			Expect(err).NotTo(HaveOccurred())

			// 状态不应被修改，仍为 detail_syncing
			status, getErr := GetRepoStatus(ctx, db, info.RepoKey)
			Expect(getErr).NotTo(HaveOccurred())
			Expect(status).NotTo(BeNil())
			Expect(status.RefreshStatus).To(Equal(RefreshStatusDetailSyncing))
		})

		It("should request retry when suppressed tags arrive during another sync", func() {
			err := UpsertRepoStatus(ctx, db, &RepoSnapshotStatus{
				RepoKey:       info.RepoKey,
				RefreshStatus: RefreshStatusDetailSyncing,
			})
			Expect(err).NotTo(HaveOccurred())

			err = syncer.SyncDetails(ctx, info, "", []string{"v1.0.0"})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("retry later to recheck suppressed tags"))
		})
	})
})
