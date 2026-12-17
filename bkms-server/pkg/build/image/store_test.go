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

package build

import (
	"context"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	svccfg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/crypto"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("AppBuildConfig store", func() {
	var db *mongo.Database
	var ctx context.Context

	var codeRepoAppID, imageAppID string
	var codeRepoBuildCfg, imageBuildCfg AppBuildConfig

	BeforeEach(func() {
		var err error

		// Patch global config to set encrypt secret
		secret, err := crypto.GenerateKey(32)
		Expect(err).NotTo(HaveOccurred())
		svccfg.G = &svccfg.Config{Encrypt: svccfg.EncryptConfig{Secret: secret}}

		db = testutil.NewDB(GinkgoT())

		ctx = testutil.NewDefaultTenantContext()
		codeRepoAppID = "code-repo-app-id-" + stringx.Random(6)
		imageAppID = "image-app-id-" + stringx.Random(6)

		// 源码来源应用构建配置
		codeRepoBuildCfg = AppBuildConfig{
			AppID:      codeRepoAppID,
			SourceType: SourceTypeCodeRepository,
			CodeRepo: &CodeRepoConfig{
				CodeRepo: CodeRepo{
					Type:      RepositoryTypeTGit,
					RepoAlias: "octocat/hello-world",
					RepoURL:   "https://github.com/octocat/hello-world",
				},
				CodeRepoBuildConfig: CodeRepoBuildConfig{
					DefaultBranch: "main",
					DockerBuildArgs: map[string]string{
						"buildNo": "1",
					},
					ImageBuildMode: ImageBuildModePlatform,
					PlatformBuildConfig: &PlatformBuildConfig{
						BuilderImage: "golang:1.24",
						RunnerImage:  "debian:12",
						Commands: &BuildCommands{
							PreBuild:   []string{"go mod download"},
							Build:      []string{"go build -o app ./cmd/server"},
							RuntimeEnv: []string{"apt-get update"},
							Start:      "./app",
						},
						ExtraFiles: []string{"data/key.pem", "certs"},
					},
				},
			},
		}

		// 镜像来源应用构建配置
		imageBuildCfg = AppBuildConfig{
			AppID:      imageAppID,
			SourceType: SourceTypeImageRegistry,
			Image: &ImageConfig{
				Name:     "hub.bktencent.com/bkapps/echo-server",
				Username: "admin",
				Password: "password",
			},
		}
	})

	Context("CreateAppBuildConfig", func() {
		It("should split the config into a build source and a default build config", func() {
			Expect(CreateAppBuildConfig(ctx, db, &codeRepoBuildCfg, "alice")).To(Succeed())
			Expect(codeRepoBuildCfg.ConfigID.IsZero()).To(BeFalse())
			Expect(codeRepoBuildCfg.ConfigName).To(Equal(DefaultConfigName))

			src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(codeRepoAppID))
			Expect(err).NotTo(HaveOccurred())
			Expect(src.DefaultConfigID).To(HaveValue(Equal(codeRepoBuildCfg.ConfigID)))
			Expect(src.SourceType).To(Equal(SourceTypeCodeRepository))
			Expect(src.CodeRepo).To(Equal(&codeRepoBuildCfg.CodeRepo.CodeRepo))

			// 来源类型与代码库只保存在构建来源上
			var raw struct {
				SourceType *string `bson:"sourceType"`
				CodeRepo   struct {
					RepoURL       *string `bson:"repoURL"`
					DefaultBranch string  `bson:"defaultBranch"`
				} `bson:"codeRepo"`
				Name    string `bson:"name"`
				Creator string `bson:"creator"`
				Updater string `bson:"updater"`
			}
			Expect(store.Of(db, BuildConfigMeta).Collection().
				FindOne(ctx, bson.M{"_id": codeRepoBuildCfg.ConfigID}).Decode(&raw)).To(Succeed())
			Expect(raw.SourceType).To(BeNil())
			Expect(raw.CodeRepo.RepoURL).To(BeNil())
			Expect(raw.CodeRepo.DefaultBranch).To(Equal("main"))
			Expect(raw.Name).To(Equal(DefaultConfigName))
			Expect(raw.Creator).To(Equal("alice"))
			Expect(raw.Updater).To(Equal("alice"))

			cfg, err := GetAppBuildConfig(ctx, db, codeRepoAppID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.ConfigID).To(Equal(codeRepoBuildCfg.ConfigID))
			Expect(cfg.ConfigName).To(Equal(DefaultConfigName))
			Expect(cfg.SourceType).To(Equal(SourceTypeCodeRepository))
			Expect(cfg.CodeRepo).To(Equal(codeRepoBuildCfg.CodeRepo))
			Expect(cfg.CreatedAt).NotTo(BeZero())
		})

		It("should store the pipeline on the build source and its params on the build config", func() {
			appID := "pipeline-app-id-" + stringx.Random(6)
			pipelineCfg := &AppBuildConfig{
				AppID:      appID,
				SourceType: SourceTypePipeline,
				Pipeline:   &PipelineConfig{PipelineID: "p-123", Params: map[string]string{"TARGET_ARCH": "amd64"}},
			}
			Expect(CreateAppBuildConfig(ctx, db, pipelineCfg, "alice")).To(Succeed())

			src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(src.PipelineID).To(Equal("p-123"))

			var raw struct {
				Pipeline struct {
					PipelineID *string           `bson:"pipelineID"`
					Params     map[string]string `bson:"params"`
				} `bson:"pipeline"`
			}
			Expect(store.Of(db, BuildConfigMeta).Collection().
				FindOne(ctx, bson.M{"_id": pipelineCfg.ConfigID}).Decode(&raw)).To(Succeed())
			Expect(raw.Pipeline.PipelineID).To(BeNil())
			Expect(raw.Pipeline.Params).To(Equal(map[string]string{"TARGET_ARCH": "amd64"}))

			cfg, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Pipeline).To(Equal(pipelineCfg.Pipeline))

			// 改为其他来源时清除来源上的流水线
			cfg.SourceType, cfg.Pipeline = SourceTypeImageRegistry, nil
			cfg.Image = &ImageConfig{Name: "library/nginx"}
			Expect(UpdateAppBuildConfig(ctx, db, cfg, "bob")).To(Succeed())
			src, err = store.Of(db, BuildSourceMeta).Get(ctx, ByApp(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(src.PipelineID).To(BeEmpty())
		})

		It("should return error and keep no build config when the app already has one", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())

			dup := imageBuildCfg
			dup.ConfigName = "another"
			Expect(CreateAppBuildConfig(ctx, db, &dup, "alice")).To(MatchError(store.ErrDuplicate))

			count, err := store.Of(db, BuildConfigMeta).Count(ctx, ByApp(imageAppID))
			Expect(err).NotTo(HaveOccurred())
			Expect(count).To(Equal(int64(1)))
		})

		It("should reject build configs with the same name in one app", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())

			configs := store.Of(db, BuildConfigMeta)
			err := configs.Create(ctx, &BuildConfig{AppID: imageAppID, Name: DefaultConfigName})
			Expect(err).To(MatchError(store.ErrDuplicate))
			Expect(configs.Create(ctx, &BuildConfig{AppID: imageAppID, Name: "release"})).To(Succeed())
			// 已软删除的配置不占用名称
			Expect(configs.Create(ctx, &BuildConfig{AppID: imageAppID, Name: "release", Deleted: true})).To(Succeed())
		})

		It("should encrypt the image password in db without touching the caller's object", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())
			Expect(imageBuildCfg.Image.Password).To(Equal("password"))

			// 绕过 Decode 钩子直接读取库中的原始文档
			var raw BuildConfig
			Expect(store.Of(db, BuildConfigMeta).Collection().
				FindOne(ctx, bson.M{"appID": imageAppID}).Decode(&raw)).To(Succeed())
			Expect(raw.Image.Password).NotTo(BeEmpty())
			Expect(raw.Image.Password).NotTo(Equal("password"))

			cfg, err := GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Image.Password).To(Equal("password"))
			Expect(cfg.CodeRepo).To(BeNil())
		})
	})

	Context("UpdateAppBuildConfig", func() {
		It("should update build config and build source successfully", func() {
			Expect(CreateAppBuildConfig(ctx, db, &codeRepoBuildCfg, "alice")).To(Succeed())

			codeRepoBuildCfg.CodeRepo.RepoURL = "https://github.com/octocat/hello-world-2"
			codeRepoBuildCfg.CodeRepo.SourceDir = "test-dir"
			codeRepoBuildCfg.CodeRepo.Dockerfile = "Dockerfile"
			codeRepoBuildCfg.CodeRepo.DefaultBranch = "dev"
			codeRepoBuildCfg.CodeRepo.PlatformBuildConfig = &PlatformBuildConfig{
				BuilderImage: "golang:1.25",
				RunnerImage:  "ubuntu:24.04",
				Commands: &BuildCommands{
					PreBuild:   []string{"go env -w GOPROXY=https://goproxy.cn"},
					Build:      []string{"make build"},
					RuntimeEnv: []string{"apt-get install -y ca-certificates"},
					Start:      "./server",
				},
				ExtraFiles: []string{"data/*.pem"},
			}
			// 名称不随更新改变
			codeRepoBuildCfg.ConfigName = "renamed"
			Expect(UpdateAppBuildConfig(ctx, db, &codeRepoBuildCfg, "bob")).To(Succeed())

			cfg, err := GetAppBuildConfig(ctx, db, codeRepoAppID)
			Expect(err).NotTo(HaveOccurred())
			// 传入的配置回填库中的更新时间，接口直接用它响应
			Expect(codeRepoBuildCfg.UpdatedAt).To(BeTemporally("~", cfg.UpdatedAt, time.Millisecond))
			Expect(cfg.ConfigName).To(Equal(DefaultConfigName))
			Expect(cfg.CodeRepo.RepoURL).To(Equal("https://github.com/octocat/hello-world-2"))
			Expect(cfg.CodeRepo.SourceDir).To(Equal("test-dir"))
			Expect(cfg.CodeRepo.Dockerfile).To(Equal("Dockerfile"))
			Expect(cfg.CodeRepo.DefaultBranch).To(Equal("dev"))
			Expect(cfg.CodeRepo.PlatformBuildConfig).To(Equal(&PlatformBuildConfig{
				BuilderImage: "golang:1.25",
				RunnerImage:  "ubuntu:24.04",
				Commands: &BuildCommands{
					PreBuild:   []string{"go env -w GOPROXY=https://goproxy.cn"},
					Build:      []string{"make build"},
					RuntimeEnv: []string{"apt-get install -y ca-certificates"},
					Start:      "./server",
				},
				ExtraFiles: []string{"data/*.pem"},
			}))

			raw, err := store.Of(db, BuildConfigMeta).Get(ctx, ByApp(codeRepoAppID))
			Expect(err).NotTo(HaveOccurred())
			Expect(raw.Creator).To(Equal("alice"))
			Expect(raw.Updater).To(Equal("bob"))
		})

		It("should remove optional configs that are cleared in the update", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())

			imageBuildCfg.SourceType = SourceTypeCodeRepository
			imageBuildCfg.Image = nil
			imageBuildCfg.CodeRepo = codeRepoBuildCfg.CodeRepo
			Expect(UpdateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())

			cfg, err := GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.SourceType).To(Equal(SourceTypeCodeRepository))
			Expect(cfg.Image).To(BeNil())
			Expect(cfg.CodeRepo.RepoURL).To(Equal("https://github.com/octocat/hello-world"))

			cfg.SourceType = SourceTypeImageRegistry
			cfg.CodeRepo = nil
			cfg.Image = &ImageConfig{Name: "hub.bktencent.com/bkapps/echo-server"}
			Expect(UpdateAppBuildConfig(ctx, db, cfg, "alice")).To(Succeed())

			cfg, err = GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.CodeRepo).To(BeNil())
			src, err := store.Of(db, BuildSourceMeta).Get(ctx, ByApp(imageAppID))
			Expect(err).NotTo(HaveOccurred())
			Expect(src.CodeRepo).To(BeNil())
		})

		It("should return ErrConfigNotFound when the app has no build config", func() {
			err := UpdateAppBuildConfig(
				ctx, db, &AppBuildConfig{AppID: "non-existent-app-id", ConfigID: bson.NewObjectID()}, "alice",
			)
			Expect(err).To(MatchError(ErrConfigNotFound))
		})

		It("should require the config ID", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())

			err := UpdateAppBuildConfig(ctx, db, &AppBuildConfig{AppID: imageAppID}, "bob")
			Expect(err).To(MatchError(ContainSubstring("config ID is required")))
		})
	})

	Context("GetAppBuildConfig", func() {
		It("should return ErrConfigNotFound when build config with given appID does not exist", func() {
			cfg, err := GetAppBuildConfig(ctx, db, "non-existent-app-id")
			Expect(err).To(MatchError(ErrConfigNotFound))
			Expect(cfg).To(BeNil())
		})

		It("should return ErrConfigNotFound when the default build config is missing", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())
			Expect(store.Of(db, BuildConfigMeta).Delete(ctx, ByApp(imageAppID))).To(Succeed())

			_, err := GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).To(MatchError(ErrConfigNotFound))
		})

		It("should return ErrConfigNotFound when the default build config is soft deleted", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())
			Expect(store.Of(db, BuildConfigMeta).Update(
				ctx, &BuildConfig{Deleted: true}, store.UpdateSelected("deleted"), ByApp(imageAppID),
			)).To(Succeed())

			_, err := GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).To(MatchError(ErrConfigNotFound))
			Expect(UpdateAppBuildConfig(ctx, db, &imageBuildCfg, "bob")).To(MatchError(ErrConfigNotFound))
		})

		It("should return ErrConfigNotFound when the app has a build source but no default build config", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())
			_, err := store.Of(db, BuildSourceMeta).Collection().
				UpdateOne(ctx, bson.M{"appID": imageAppID}, bson.M{"$unset": bson.M{"defaultConfigID": ""}})
			Expect(err).NotTo(HaveOccurred())

			_, err = GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).To(MatchError(ErrConfigNotFound))
		})
	})

	Context("DeleteAppBuildConfigs", func() {
		It("should delete the build source and all build configs of the app", func() {
			Expect(CreateAppBuildConfig(ctx, db, &imageBuildCfg, "alice")).To(Succeed())
			release := &BuildConfig{AppID: imageAppID, Name: "release"}
			Expect(store.Of(db, BuildConfigMeta).Create(ctx, release)).To(Succeed())
			Expect(CreateAppBuildConfig(ctx, db, &codeRepoBuildCfg, "alice")).To(Succeed())

			Expect(DeleteAppBuildConfigs(ctx, db, imageAppID)).To(Succeed())
			// 不存在时不报错
			Expect(DeleteAppBuildConfigs(ctx, db, imageAppID)).To(Succeed())

			count, err := store.Of(db, BuildConfigMeta).Count(ctx, ByApp(imageAppID))
			Expect(err).NotTo(HaveOccurred())
			Expect(count).To(BeZero())
			_, err = GetAppBuildConfig(ctx, db, imageAppID)
			Expect(err).To(MatchError(ErrConfigNotFound))

			_, err = GetAppBuildConfig(ctx, db, codeRepoAppID)
			Expect(err).NotTo(HaveOccurred())
		})
	})
})

var _ = Describe("RecordStore", func() {
	var db *mongo.Database
	var records *RecordStore
	var ctx context.Context

	var workspaceID, appID string
	var buildRecordA, buildRecordB Record
	var buildID1, buildID2 string

	listPage := func(keyword string, page, size int64) *store.Page[Record] {
		result, err := records.ListPage(
			ctx, page, size, ByApp(appID), RecordKeywordMatches(keyword), store.Desc("createdAt"),
		)
		Expect(err).NotTo(HaveOccurred())
		return result
	}

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		records = store.Of(db, RecordMeta)

		ctx = testutil.NewDefaultTenantContext()
		workspaceID = "test-workspace-" + stringx.Random(6)
		appID = "test-app-" + stringx.Random(6) + "-" + stringx.Random(6)
		buildID1, buildID2 = "b-123", "b-456"

		buildRecordA = Record{
			WorkspaceID: workspaceID,
			AppID:       appID,
			BuildID:     buildID1,
			Params: map[string]string{
				"foo": "bar",
			},
			Status:   StatusFailed,
			Artifact: "",
			Operator: "admin",
			// 早于 B 创建，避免两条记录落在同一毫秒导致排序不稳定
			CreatedAt: time.Now().Add(-time.Minute),
		}
		buildRecordB = Record{
			WorkspaceID: workspaceID,
			AppID:       appID,
			BuildID:     buildID2,
			Status:      StatusSuccess,
			Params: map[string]string{
				"foo": "bar",
			},
			Artifact: "hub.bktencent.com/bkapps/helm-application:v1.0.0",
			Operator: "blueking",
		}
	})

	Context("Create List Update Get", func() {
		It("should create, list, update and get build record successfully", func() {
			// Create
			Expect(CreateRecord(ctx, db, &buildRecordA)).To(Succeed())
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())

			// List：按创建时间倒序，第一页是后创建的 B
			page := listPage("", 1, 1)
			Expect(page.Total).To(Equal(int64(2)))
			Expect(page.HasNext).To(BeTrue())
			Expect(page.Items).To(HaveLen(1))
			Expect(page.Items[0].BuildID).To(Equal(buildID2))

			// Update
			buildRecordA.Status = StatusRunning
			buildRecordA.Extras = map[string]string{"commitID": "abc"}
			Expect(UpdateRecord(ctx, records, &buildRecordA)).To(Succeed())

			// Get
			r, err := records.Get(ctx, ByBuild(appID, "b-123"))
			Expect(err).NotTo(HaveOccurred())
			Expect(r.AppID).To(Equal(appID))
			Expect(r.BuildID).To(Equal(buildID1))
			Expect(r.Status).To(Equal(StatusRunning))
			Expect(r.Extras).To(Equal(map[string]string{"commitID": "abc"}))
			Expect(r.Operator).To(Equal("admin"))
			Expect(r.CreatedAt).NotTo(BeZero())
		})

		It("should return ErrRecordNotFound when build record does not exist", func() {
			_, err := records.Get(ctx, ByBuild(appID, "missing-build"))
			Expect(err).To(MatchError(ErrRecordNotFound))

			err = UpdateRecord(ctx, records, &Record{AppID: appID, BuildID: "missing-build"})
			Expect(err).To(MatchError(ErrRecordNotFound))
		})

		It("should return error when build record with same index already exists", func() {
			// First call should succeed
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())

			// Second call with same appID & buildID should fail
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(MatchError(store.ErrDuplicate))
		})

		It("list with keyword match artifact", func() {
			Expect(CreateRecord(ctx, db, &buildRecordA)).To(Succeed())
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())

			page := listPage("v1.0.0", 1, 1)
			Expect(page.Total).To(Equal(int64(1)))
			Expect(page.HasNext).To(BeFalse())
			Expect(page.Items).To(HaveLen(1))
		})

		It("list with keyword match operator", func() {
			Expect(CreateRecord(ctx, db, &buildRecordA)).To(Succeed())
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())

			page := listPage("ADMIN", 1, 1)
			Expect(page.Total).To(Equal(int64(1)))
			Expect(page.Items).To(HaveLen(1))
			Expect(page.Items[0].Operator).To(Equal("admin"))
		})
	})

	Context("Image digest", func() {
		newSucceeded := func(buildID, tag, digest string, endedAt time.Time) *Record {
			return &Record{
				WorkspaceID: workspaceID,
				AppID:       appID,
				BuildID:     buildID,
				Params:      map[string]string{pipelineparam.ImageTag: tag},
				Status:      StatusSuccess,
				ImageDigest: digest,
				EndedAt:     endedAt,
			}
		}

		It("should update image digest without touching other fields", func() {
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())

			Expect(UpdateRecordImageDigest(ctx, records, appID, buildID2, "sha256:aaa")).To(Succeed())

			r, err := records.Get(ctx, ByBuild(appID, buildID2))
			Expect(err).NotTo(HaveOccurred())
			Expect(r.ImageDigest).To(Equal("sha256:aaa"))
			Expect(r.Status).To(Equal(StatusSuccess))
			Expect(r.Artifact).To(Equal(buildRecordB.Artifact))
		})

		It("should keep the image digest recorded first", func() {
			Expect(CreateRecord(ctx, db, &buildRecordB)).To(Succeed())
			Expect(UpdateRecordImageDigest(ctx, records, appID, buildID2, "sha256:first")).To(Succeed())

			err := UpdateRecordImageDigest(ctx, records, appID, buildID2, "sha256:second")
			Expect(err).To(MatchError(ErrRecordNotFound))
			r, err := records.Get(ctx, ByBuild(appID, buildID2))
			Expect(err).NotTo(HaveOccurred())
			Expect(r.ImageDigest).To(Equal("sha256:first"))
		})

		It("should return ErrRecordNotFound when updating digest of a missing record", func() {
			err := UpdateRecordImageDigest(ctx, records, appID, "missing-build", "sha256:aaa")
			Expect(err).To(MatchError(ErrRecordNotFound))
		})

		It("should match the latest succeeded record by both tag and digest", func() {
			now := time.Now()
			Expect(CreateRecord(ctx, db, newSucceeded("b-old", "v1", "sha256:aaa", now.Add(-time.Hour)))).To(Succeed())
			Expect(CreateRecord(ctx, db, newSucceeded("b-new", "v1", "sha256:aaa", now))).To(Succeed())
			// 同 digest 不同 tag（构建缓存全部命中）不能串到 v1 上
			Expect(CreateRecord(ctx, db, newSucceeded("b-v2", "v2", "sha256:aaa", now.Add(time.Hour)))).To(Succeed())
			failed := newSucceeded("b-failed", "v1", "sha256:aaa", now.Add(2*time.Hour))
			failed.Status = StatusFailed
			Expect(CreateRecord(ctx, db, failed)).To(Succeed())
			otherApp := newSucceeded("b-other-app", "v1", "sha256:aaa", now.Add(3*time.Hour))
			otherApp.AppID = appID + "-other"
			Expect(CreateRecord(ctx, db, otherApp)).To(Succeed())

			result, err := LatestSucceededRecordsByImages(ctx, records, appID, map[string]string{"v1": "sha256:aaa"})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveLen(1))
			Expect(result["v1"].BuildID).To(Equal("b-new"))
		})

		It("should not match when the tag was overwritten by another image", func() {
			Expect(CreateRecord(ctx, db, newSucceeded("b-1", "v1", "sha256:aaa", time.Now()))).To(Succeed())

			pushed := map[string]string{"v1": "sha256:pushed"}
			result, err := LatestSucceededRecordsByImages(ctx, records, appID, pushed)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(BeEmpty())
		})

		It("should pair tag and digest within the same record", func() {
			now := time.Now()
			// tag 与 digest 各自落在当前页集合内，但不是同一对
			Expect(CreateRecord(ctx, db, newSucceeded("b-cross", "v1", "sha256:bbb", now))).To(Succeed())
			Expect(CreateRecord(ctx, db, newSucceeded("b-v2", "v2", "sha256:bbb", now.Add(-time.Hour)))).To(Succeed())

			result, err := LatestSucceededRecordsByImages(
				ctx, records, appID, map[string]string{"v1": "sha256:aaa", "v2": "sha256:bbb"},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveLen(1))
			Expect(result["v2"].BuildID).To(Equal("b-v2"))
		})

		It("should skip images whose digest is not synced yet", func() {
			Expect(CreateRecord(ctx, db, newSucceeded("b-1", "v1", "", time.Now()))).To(Succeed())

			result, err := LatestSucceededRecordsByImages(ctx, records, appID, map[string]string{"v1": ""})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(BeEmpty())
		})
	})
})

var _ = Describe("CreateRecord Auto-increment Num", func() {
	var db *mongo.Database
	var ctx context.Context

	newRecord := func(appID, buildPrefix string) *Record {
		return &Record{
			WorkspaceID: "ws-num-test",
			AppID:       appID,
			BuildID:     buildPrefix + stringx.Random(6),
			Status:      StatusRunning,
			Operator:    "admin",
		}
	}

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		ctx = testutil.NewDefaultTenantContext()
	})

	It("should assign Num=1 for the first build record of an AppID", func() {
		record := newRecord("num-test-app-"+stringx.Random(6), "build-first-")
		Expect(CreateRecord(ctx, db, record)).To(Succeed())
		Expect(record.Num).To(Equal(int64(1)))
	})

	It("should auto-increment Num for consecutive builds of the same AppID", func() {
		appID := "num-test-app-" + stringx.Random(6)

		for i := int64(1); i <= 5; i++ {
			record := newRecord(appID, "build-seq-")
			Expect(CreateRecord(ctx, db, record)).To(Succeed())
			Expect(record.Num).To(Equal(i))
		}
	})

	It("should maintain independent Num sequences for different AppIDs", func() {
		appIDA := "num-test-appA-" + stringx.Random(6)
		appIDB := "num-test-appB-" + stringx.Random(6)

		// 为 AppID A 创建 3 条记录
		for i := int64(1); i <= 3; i++ {
			record := newRecord(appIDA, "buildA-")
			Expect(CreateRecord(ctx, db, record)).To(Succeed())
			Expect(record.Num).To(Equal(i))
		}

		// 为 AppID B 创建 2 条记录，序号应从 1 开始独立递增
		for i := int64(1); i <= 2; i++ {
			record := newRecord(appIDB, "buildB-")
			Expect(CreateRecord(ctx, db, record)).To(Succeed())
			Expect(record.Num).To(Equal(i))
		}

		// 再为 AppID A 创建一条，序号应为 4
		recordA4 := newRecord(appIDA, "buildA-")
		Expect(CreateRecord(ctx, db, recordA4)).To(Succeed())
		Expect(recordA4.Num).To(Equal(int64(4)))
	})
})

var _ = Describe("ListBuildConfigNames", func() {
	It("returns names for the requested ids including soft-deleted configs", func() {
		db := testutil.NewDB(GinkgoT())
		ctx := testutil.NewDefaultTenantContext()
		appID := "name-map-app-" + stringx.Random(8)

		Expect(CreateAppBuildConfig(ctx, db, &AppBuildConfig{
			AppID: appID, SourceType: SourceTypePipeline,
			Pipeline: &PipelineConfig{PipelineID: "p-1"},
		}, "tester")).To(Succeed())
		def, err := GetAppBuildConfig(ctx, db, appID)
		Expect(err).NotTo(HaveOccurred())

		triton := &BuildConfig{AppID: appID, Name: "triton"}
		Expect(store.Of(db, BuildConfigMeta).Create(ctx, triton)).To(Succeed())
		Expect(store.Of(db, BuildConfigMeta).Update(
			ctx, &BuildConfig{Deleted: true}, store.UpdateSelected("deleted"),
			ByApp(appID), store.ByID(triton.ID),
		)).To(Succeed())

		names, err := ListBuildConfigNames(ctx, db, appID, []bson.ObjectID{def.ConfigID, triton.ID})
		Expect(err).NotTo(HaveOccurred())
		Expect(names[def.ConfigID]).NotTo(BeEmpty())
		Expect(names[triton.ID]).To(Equal("triton"))

		empty, err := ListBuildConfigNames(ctx, db, appID, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(empty).To(BeEmpty())
	})
})

var _ = Describe("GetAppBuildConfigForBuild", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		appID  string
		defCfg *AppBuildConfig
		triton *BuildConfig
	)

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		ctx = testutil.NewDefaultTenantContext()
		appID = "resolve-app-" + stringx.Random(8)

		Expect(CreateAppBuildConfig(ctx, db, &AppBuildConfig{
			AppID:      appID,
			SourceType: SourceTypePipeline,
			Pipeline:   &PipelineConfig{PipelineID: "p-shared"},
			TagConfig: TagConfig{
				Type:       VersionTypeCustom,
				CustomOpts: &CustomTagOpts{Prefix: "def"},
			},
		}, "tester")).To(Succeed())
		Expect(store.Of(db, BuildConfigMeta).Update(
			ctx,
			&BuildConfig{Name: "build"},
			store.UpdateSelected("name"),
			ByApp(appID),
		)).To(Succeed())

		var err error
		defCfg, err = GetAppBuildConfig(ctx, db, appID)
		Expect(err).NotTo(HaveOccurred())
		Expect(defCfg.ConfigName).To(Equal("build"))

		triton = &BuildConfig{
			AppID: appID,
			Name:  "triton",
			TagConfig: TagConfig{
				Type:       VersionTypeCustom,
				CustomOpts: &CustomTagOpts{Prefix: "tri"},
			},
		}
		Expect(store.Of(db, BuildConfigMeta).Create(ctx, triton)).To(Succeed())
		Expect(triton.ID.IsZero()).To(BeFalse())
	})

	It("treats an empty string the same as omitting the id and returns the default config", func() {
		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.ConfigID).To(Equal(defCfg.ConfigID))
		Expect(cfg.ConfigName).To(Equal("build"))
		Expect(cfg.Pipeline.PipelineID).To(Equal("p-shared"))
	})

	DescribeTable("treats blank strings the same as omitting the id",
		func(raw string) {
			cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, raw)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.ConfigID).To(Equal(defCfg.ConfigID))
			Expect(cfg.ConfigName).To(Equal(defCfg.ConfigName))
		},
		Entry("spaces", "   "),
		Entry("tabs and newline", " \t\n "),
	)

	It("returns the selected config composed with the app build source", func() {
		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, triton.ID.Hex())
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.ConfigID).To(Equal(triton.ID))
		Expect(cfg.ConfigName).To(Equal("triton"))
		Expect(cfg.AppID).To(Equal(appID))
		Expect(cfg.TagConfig.CustomOpts.Prefix).To(Equal("tri"))
		Expect(cfg.Pipeline.PipelineID).To(Equal("p-shared"))
	})

	DescribeTable("returns a parameter error for an illegal hex id",
		func(raw string) {
			cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, raw)
			Expect(cfg).To(BeNil())
			Expect(err).To(MatchError(ErrInvalidBuildConfigID))
			Expect(err).NotTo(MatchError(ErrConfigNotFound))
		},
		Entry("not hex", "not-a-hex"),
		Entry("too short", "abc123"),
	)

	It("returns ErrConfigNotFound when the id does not exist", func() {
		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, bson.NewObjectID().Hex())
		Expect(cfg).To(BeNil())
		Expect(err).To(MatchError(ErrConfigNotFound))
	})

	It("returns ErrConfigNotFound when the config is soft deleted", func() {
		Expect(store.Of(db, BuildConfigMeta).Update(
			ctx, &BuildConfig{Deleted: true}, store.UpdateSelected("deleted"), ByApp(appID), store.ByID(triton.ID),
		)).To(Succeed())

		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, triton.ID.Hex())
		Expect(cfg).To(BeNil())
		Expect(err).To(MatchError(ErrConfigNotFound))
	})

	It("returns ErrConfigNotFound when the config belongs to another app", func() {
		otherAppID := "resolve-other-" + stringx.Random(8)
		Expect(CreateAppBuildConfig(ctx, db, &AppBuildConfig{
			AppID:      otherAppID,
			SourceType: SourceTypePipeline,
			Pipeline:   &PipelineConfig{PipelineID: "p-other"},
		}, "tester")).To(Succeed())
		other, err := GetAppBuildConfig(ctx, db, otherAppID)
		Expect(err).NotTo(HaveOccurred())

		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, other.ConfigID.Hex())
		Expect(cfg).To(BeNil())
		Expect(err).To(MatchError(ErrConfigNotFound))
	})

	It("returns ErrConfigNotFound when the id is omitted and the app has no default config", func() {
		_, err := store.Of(db, BuildSourceMeta).Collection().UpdateOne(
			ctx, bson.M{"appID": appID}, bson.M{"$unset": bson.M{"defaultConfigID": ""}},
		)
		Expect(err).NotTo(HaveOccurred())

		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, "")
		Expect(cfg).To(BeNil())
		Expect(err).To(MatchError(ErrConfigNotFound))
	})

	It("returns ErrConfigNotFound when the id is omitted and the default config is soft deleted", func() {
		Expect(store.Of(db, BuildConfigMeta).Update(
			ctx, &BuildConfig{Deleted: true}, store.UpdateSelected("deleted"),
			ByApp(appID), store.ByID(defCfg.ConfigID),
		)).To(Succeed())

		cfg, err := GetAppBuildConfigForBuild(ctx, db, appID, "  ")
		Expect(cfg).To(BeNil())
		Expect(err).To(MatchError(ErrConfigNotFound))
	})
})
