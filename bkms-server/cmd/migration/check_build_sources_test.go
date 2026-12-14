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

package migration

import (
	"bytes"
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("check_build_sources", func() {
	var (
		ctx        context.Context
		db         *mongo.Database
		tenantID   string
		configColl *mongo.Collection
		sourceColl *mongo.Collection
	)

	// legacyConfig 模拟旧版本写入的构建配置：来源类型与代码库在配置上，没有名称
	legacyConfig := func(appID, repoURL string, updatedAt time.Time) bson.ObjectID {
		id := bson.NewObjectID()
		_, err := configColl.InsertOne(ctx, bson.M{
			"_id":        id,
			"appID":      appID,
			"tenantID":   tenantID,
			"sourceType": string(imagebuild.SourceTypeCodeRepository),
			"codeRepo": bson.M{
				"type":          string(imagebuild.RepositoryTypeTGit),
				"repoAlias":     "demo/repo",
				"repoURL":       repoURL,
				"defaultBranch": "main",
			},
			"createdAt": updatedAt,
			"updatedAt": updatedAt,
		})
		Expect(err).NotTo(HaveOccurred())
		return id
	}

	seedApp := func(appIDs ...string) {
		for _, appID := range appIDs {
			app := bson.M{"id": appID, "tenantID": tenantID, "workspaceID": "ws", "name": appID}
			_, err := db.Collection(bkmsapp.AppMeta.Collection).InsertOne(ctx, app)
			Expect(err).NotTo(HaveOccurred())
		}
	}

	problems := func(summary *checkBuildSourcesSummary) []string {
		result := make([]string, 0, len(summary.Findings))
		for _, f := range summary.Findings {
			result = append(result, f.AppID+":"+f.Problem)
		}
		return result
	}

	run := func(fix bool) *checkBuildSourcesSummary {
		summary, err := runCheckBuildSources(ctx, db, fix)
		Expect(err).NotTo(HaveOccurred())
		return summary
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		tenantID, _ = tenant.GetTenantID(ctx)
		db = testutil.NewDB(GinkgoT())
		configColl = db.Collection(imagebuild.BuildConfigMeta.Collection)
		sourceColl = db.Collection(imagebuild.BuildSourceMeta.Collection)
		Expect(testutil.CleanupMetaColl(imagebuild.BuildConfigMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(imagebuild.BuildSourceMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
	})

	It("reports nothing for data written by the new version", func() {
		seedApp("clean-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "clean-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
			Image:      &imagebuild.ImageConfig{Name: "library/nginx"},
		}, "alice")).To(Succeed())

		summary := run(true)

		Expect(summary.Findings).To(BeEmpty())
		var out bytes.Buffer
		writeCheckBuildSourcesOutput(&out, summary)
		Expect(out.String()).To(Equal("problem count: 0\n"))
	})

	It("creates the build source for apps created by the old version", func() {
		seedApp("old-created-app")
		configID := legacyConfig("old-created-app", "https://git.example.com/demo.git", time.Now())

		Expect(problems(run(false))).To(ConsistOf(
			"old-created-app:"+buildSourceProblemMissingSource,
			"old-created-app:"+buildSourceProblemMissingName,
			"old-created-app:"+buildSourceProblemMissingDeleted,
		))
		// 只排查时不修改数据
		_, err := imagebuild.GetAppBuildConfig(ctx, db, "old-created-app")
		Expect(err).To(MatchError(imagebuild.ErrConfigNotFound))

		run(true)

		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "old-created-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.ConfigID).To(Equal(configID))
		Expect(cfg.ConfigName).To(Equal(imagebuild.DefaultConfigName))
		Expect(cfg.SourceType).To(Equal(imagebuild.SourceTypeCodeRepository))
		Expect(cfg.CodeRepo.Type).To(Equal(imagebuild.RepositoryTypeTGit))
		Expect(cfg.CodeRepo.RepoURL).To(Equal("https://git.example.com/demo.git"))
		Expect(cfg.CodeRepo.DefaultBranch).To(Equal("main"))

		var raw bson.M
		Expect(configColl.FindOne(ctx, bson.M{"_id": configID}).Decode(&raw)).To(Succeed())
		Expect(raw).NotTo(HaveKey("sourceType"))
		Expect(raw).To(HaveKeyWithValue("name", imagebuild.DefaultConfigName))
		Expect(raw).To(HaveKeyWithValue("deleted", false))

		Expect(run(false).Findings).To(BeEmpty())
	})

	It("names the configs left empty by the earlier migration", func() {
		seedApp("empty-name-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "empty-name-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
			Image:      &imagebuild.ImageConfig{Name: "library/nginx"},
		}, "alice")).To(Succeed())
		_, err := configColl.UpdateMany(ctx, bson.M{"appID": "empty-name-app"}, bson.M{"$set": bson.M{"name": ""}})
		Expect(err).NotTo(HaveOccurred())

		Expect(problems(run(true))).To(ConsistOf("empty-name-app:" + buildSourceProblemMissingName))

		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "empty-name-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.ConfigName).To(Equal(imagebuild.DefaultConfigName))
		Expect(run(false).Findings).To(BeEmpty())
	})

	It("applies the newer legacy config to the source created in the same run", func() {
		seedApp("multi-legacy-app")
		now := time.Now().Truncate(time.Millisecond)
		legacyConfig("multi-legacy-app", "https://git.example.com/older.git", now.Add(-time.Hour))
		newerID := legacyConfig("multi-legacy-app", "https://git.example.com/newer.git", now)
		// 未删除配置的名称唯一，两条都补上 deleted 前要能区分
		_, err := configColl.UpdateByID(ctx, newerID, bson.M{"$set": bson.M{"name": "newer"}})
		Expect(err).NotTo(HaveOccurred())

		run(true)

		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "multi-legacy-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.CodeRepo.RepoURL).To(Equal("https://git.example.com/newer.git"))
		Expect(run(false).Findings).To(BeEmpty())
	})

	It("moves the pipeline ID written by the old version to the source", func() {
		seedApp("pipeline-app")
		now := time.Now().Truncate(time.Millisecond)
		configID := bson.NewObjectID()
		_, err := configColl.InsertOne(ctx, bson.M{
			"_id":          configID,
			"appID":        "pipeline-app",
			"tenantID":     tenantID,
			"name":         imagebuild.DefaultConfigName,
			"deleted":      false,
			"sourceType":   string(imagebuild.SourceTypePipeline),
			"pipelineType": "p-123",
			"pipeline":     bson.M{"pipelineID": "p-123", "params": bson.M{"TARGET_ARCH": "amd64"}},
			"createdAt":    now,
			"updatedAt":    now,
		})
		Expect(err).NotTo(HaveOccurred())

		Expect(problems(run(true))).To(ConsistOf("pipeline-app:" + buildSourceProblemMissingSource))

		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "pipeline-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Pipeline).To(Equal(&imagebuild.PipelineConfig{
			PipelineID: "p-123", Params: map[string]string{"TARGET_ARCH": "amd64"},
		}))
		Expect(cfg.PipelineType()).To(Equal("p-123"))
		var raw struct {
			PipelineType *string `bson:"pipelineType"`
			Pipeline     struct {
				PipelineID *string `bson:"pipelineID"`
			} `bson:"pipeline"`
		}
		Expect(configColl.FindOne(ctx, bson.M{"_id": configID}).Decode(&raw)).To(Succeed())
		Expect(raw.PipelineType).To(BeNil())
		Expect(raw.Pipeline.PipelineID).To(BeNil())
		var rawSource bson.M
		Expect(sourceColl.FindOne(ctx, bson.M{"appID": "pipeline-app"}).Decode(&rawSource)).To(Succeed())
		Expect(rawSource).To(HaveKeyWithValue("pipelineID", "p-123"))
		Expect(rawSource).NotTo(HaveKey("pipeline"))
		Expect(run(false).Findings).To(BeEmpty())
	})

	It("keeps the newer source when legacy fields reappear", func() {
		seedApp("old-updated-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "old-updated-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
			Image:      &imagebuild.ImageConfig{Name: "library/nginx"},
		}, "alice")).To(Succeed())
		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "old-updated-app")
		Expect(err).NotTo(HaveOccurred())

		// 旧版本修改配置时会把来源类型与代码库写回配置
		_, err = configColl.UpdateByID(ctx, cfg.ConfigID, bson.M{"$set": bson.M{
			"sourceType":         string(imagebuild.SourceTypeCodeRepository),
			"codeRepo.type":      string(imagebuild.RepositoryTypeTGit),
			"codeRepo.repoURL":   "https://git.example.com/stale.git",
			"codeRepo.repoAlias": "demo/stale",
			"updatedAt":          cfg.UpdatedAt.Add(-time.Hour),
		}})
		Expect(err).NotTo(HaveOccurred())

		Expect(problems(run(true))).To(ConsistOf("old-updated-app:" + buildSourceProblemLegacyFields))

		cfg, err = imagebuild.GetAppBuildConfig(ctx, db, "old-updated-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.SourceType).To(Equal(imagebuild.SourceTypeImageRegistry))
		Expect(cfg.CodeRepo).To(BeNil())
		Expect(run(false).Findings).To(BeEmpty())
	})

	It("updates the source from legacy fields written after the source", func() {
		seedApp("old-updated-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "old-updated-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
			Image:      &imagebuild.ImageConfig{Name: "library/nginx"},
		}, "alice")).To(Succeed())
		cfg, err := imagebuild.GetAppBuildConfig(ctx, db, "old-updated-app")
		Expect(err).NotTo(HaveOccurred())

		_, err = configColl.UpdateByID(ctx, cfg.ConfigID, bson.M{
			"$set": bson.M{
				"sourceType": string(imagebuild.SourceTypeCodeRepository),
				"codeRepo": bson.M{
					"type":          string(imagebuild.RepositoryTypeTGit),
					"repoAlias":     "demo/latest",
					"repoURL":       "https://git.example.com/latest.git",
					"defaultBranch": "dev",
				},
				"updatedAt": cfg.UpdatedAt.Add(time.Hour),
			},
			"$unset": bson.M{"image": ""},
		})
		Expect(err).NotTo(HaveOccurred())

		run(true)

		cfg, err = imagebuild.GetAppBuildConfig(ctx, db, "old-updated-app")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.SourceType).To(Equal(imagebuild.SourceTypeCodeRepository))
		Expect(cfg.CodeRepo.RepoURL).To(Equal("https://git.example.com/latest.git"))
		Expect(cfg.CodeRepo.DefaultBranch).To(Equal("dev"))
		Expect(run(false).Findings).To(BeEmpty())
	})

	It("deletes sources only when the app no longer exists", func() {
		seedApp("source-only-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "source-only-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
		}, "alice")).To(Succeed())
		// 应用还在时，来源没有任何配置、也没有默认配置是正常状态
		_, err := configColl.DeleteMany(ctx, bson.M{"appID": "source-only-app"})
		Expect(err).NotTo(HaveOccurred())
		_, err = sourceColl.UpdateOne(ctx, bson.M{"appID": "source-only-app"},
			bson.M{"$unset": bson.M{"defaultConfigID": ""}})
		Expect(err).NotTo(HaveOccurred())

		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "old-deleted-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
		}, "alice")).To(Succeed())
		_, err = configColl.DeleteMany(ctx, bson.M{"appID": "old-deleted-app"})
		Expect(err).NotTo(HaveOccurred())

		Expect(problems(run(true))).To(ConsistOf("old-deleted-app:" + buildSourceProblemOrphanSource))

		count, err := sourceColl.CountDocuments(ctx, bson.M{"appID": "old-deleted-app"})
		Expect(err).NotTo(HaveOccurred())
		Expect(count).To(BeZero())
		count, err = sourceColl.CountDocuments(ctx, bson.M{"appID": "source-only-app"})
		Expect(err).NotTo(HaveOccurred())
		Expect(count).To(Equal(int64(1)))
	})

	It("only reports sources pointing to a missing default config", func() {
		seedApp("dangling-app", "deleted-default-app")
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "dangling-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
		}, "alice")).To(Succeed())
		_, err := sourceColl.UpdateOne(ctx, bson.M{"appID": "dangling-app"},
			bson.M{"$set": bson.M{"defaultConfigID": bson.NewObjectID()}})
		Expect(err).NotTo(HaveOccurred())

		// 默认配置被软删除但来源仍指向它
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      "deleted-default-app",
			SourceType: imagebuild.SourceTypeImageRegistry,
		}, "alice")).To(Succeed())
		_, err = configColl.UpdateMany(ctx, bson.M{"appID": "deleted-default-app"},
			bson.M{"$set": bson.M{"deleted": true}})
		Expect(err).NotTo(HaveOccurred())

		expected := []string{
			"dangling-app:" + buildSourceProblemDanglingConfig,
			"deleted-default-app:" + buildSourceProblemDanglingConfig,
		}
		Expect(problems(run(true))).To(ConsistOf(expected))
		Expect(problems(run(false))).To(ConsistOf(expected))

		var out bytes.Buffer
		writeCheckBuildSourcesOutput(&out, run(false))
		Expect(out.String()).To(ContainSubstring("rerun with --fix"))
	})
})
