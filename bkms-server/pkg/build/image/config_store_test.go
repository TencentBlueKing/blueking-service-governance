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

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	svccfg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/crypto"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Build config management store", func() {
	var db *mongo.Database
	var ctx context.Context
	var appID string
	var defaultCfg *AppBuildConfig

	codeRepoConfig := func(appID, branch string) *AppBuildConfig {
		return &AppBuildConfig{
			AppID:      appID,
			SourceType: SourceTypeCodeRepository,
			TagConfig:  TagConfig{Type: VersionTypeSemver},
			CodeRepo: &CodeRepoConfig{
				CodeRepo: CodeRepo{
					Type:      RepositoryTypeTGit,
					RepoAlias: "octocat/hello-world",
					RepoURL:   "https://github.com/octocat/hello-world",
				},
				CodeRepoBuildConfig: CodeRepoBuildConfig{DefaultBranch: branch},
			},
		}
	}

	addConfig := func(name, branch string) *AppBuildConfig {
		w := codeRepoConfig(appID, branch).ToBuildConfigWrite()
		w.ConfigName = name
		cfg, err := CreateBuildConfig(ctx, db, w, "bob")
		Expect(err).NotTo(HaveOccurred())
		return cfg
	}

	rawConfig := func(id bson.ObjectID) BuildConfig {
		var cfg BuildConfig
		Expect(db.Collection(BuildConfigMeta.Collection).FindOne(ctx, bson.M{"_id": id}).Decode(&cfg)).To(Succeed())
		return cfg
	}

	BeforeEach(func() {
		secret, err := crypto.GenerateKey(32)
		Expect(err).NotTo(HaveOccurred())
		svccfg.G = &svccfg.Config{Encrypt: svccfg.EncryptConfig{Secret: secret}}

		db = testutil.NewDB(GinkgoT())
		ctx = testutil.NewDefaultTenantContext()
		appID = "multi-config-app-" + stringx.Random(6)

		defaultCfg = codeRepoConfig(appID, "main")
		Expect(CreateAppBuildConfig(ctx, db, defaultCfg, "alice")).To(Succeed())
	})

	Context("CreateBuildConfig", func() {
		It("should add a non-default config sharing the build source", func() {
			cfg := addConfig("release", "release")
			Expect(cfg.ConfigID.IsZero()).To(BeFalse())
			Expect(cfg.IsDefault).To(BeFalse())
			Expect(cfg.Creator).To(Equal("bob"))

			got, err := GetAppBuildConfig(ctx, db, appID, WithConfigID(&cfg.ConfigID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ConfigName).To(Equal("release"))
			Expect(got.IsDefault).To(BeFalse())
			Expect(got.CodeRepo.RepoURL).To(Equal("https://github.com/octocat/hello-world"))
			Expect(got.CodeRepo.DefaultBranch).To(Equal("release"))
			Expect(got.Creator).To(Equal("bob"))
			Expect(got.Updater).To(Equal("bob"))

			// 默认配置不受影响
			current, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(current.ConfigID).To(Equal(defaultCfg.ConfigID))
		})

		It("should reject a duplicated name among undeleted configs", func() {
			addConfig("release", "release")
			_, err := CreateBuildConfig(ctx, db, &BuildConfigWrite{
				AppID: appID, SourceType: SourceTypeCodeRepository, ConfigName: "release",
				CodeRepo: &CodeRepoConfig{CodeRepoBuildConfig: CodeRepoBuildConfig{DefaultBranch: "dev"}},
			}, "bob")
			Expect(err).To(MatchError(ErrConfigNameDuplicated))
			Expect(err).To(MatchError(store.ErrDuplicate))
		})

		It("should allow reusing the name of a deleted config", func() {
			cfg := addConfig("release", "release")
			Expect(DeleteBuildConfig(ctx, db, appID, cfg.ConfigID, "bob")).To(Succeed())
			addConfig("release", "release-2")
		})

		It("should reject sources other than code repository", func() {
			pipelineAppID := "pipeline-app-" + stringx.Random(6)
			Expect(CreateAppBuildConfig(ctx, db, &AppBuildConfig{
				AppID: pipelineAppID, SourceType: SourceTypePipeline,
				Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "alice")).To(Succeed())

			_, err := CreateBuildConfig(ctx, db, &BuildConfigWrite{
				AppID: pipelineAppID, SourceType: SourceTypePipeline, ConfigName: "second",
				Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "bob")
			Expect(err).To(MatchError(ErrMultipleConfigsUnsupported))
		})

		It("should reject a config whose source type differs from the app", func() {
			_, err := CreateBuildConfig(ctx, db, &BuildConfigWrite{
				AppID: appID, SourceType: SourceTypePipeline, ConfigName: "p",
				Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "bob")
			Expect(err).To(MatchError(ErrSourceTypeMismatch))
		})
	})

	Context("ListAppBuildConfigs", func() {
		It("should list undeleted configs with the default first", func() {
			first := addConfig("a", "a")
			second := addConfig("b", "b")
			Expect(SetDefaultBuildConfig(ctx, db, appID, second.ConfigID)).To(Succeed())
			Expect(DeleteBuildConfig(ctx, db, appID, first.ConfigID, "bob")).To(Succeed())

			cfgs, err := ListAppBuildConfigs(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfgs).To(HaveLen(2))
			Expect(cfgs[0].ConfigID).To(Equal(second.ConfigID))
			Expect(cfgs[0].IsDefault).To(BeTrue())
			Expect(cfgs[1].ConfigID).To(Equal(defaultCfg.ConfigID))
			Expect(cfgs[1].IsDefault).To(BeFalse())
		})

		It("should return ErrConfigNotFound when the app has no build source", func() {
			_, err := ListAppBuildConfigs(ctx, db, "missing-app")
			Expect(err).To(MatchError(ErrConfigNotFound))
		})
	})

	Context("UpdateBuildConfig", func() {
		It("should update the name and content without touching the build source", func() {
			cfg := addConfig("release", "release")
			w := cfg.ToBuildConfigWrite()
			w.ConfigName = "release-v2"
			w.CodeRepo.DefaultBranch = "release-v2"
			w.CodeRepo.RepoURL = "https://github.com/octocat/ignored"
			updated, err := UpdateBuildConfig(ctx, db, w, "carol")
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.Updater).To(Equal("carol"))
			Expect(updated.Creator).To(Equal("bob"))
			Expect(updated.CreatedAt).To(BeTemporally("~", cfg.CreatedAt))

			got, err := GetAppBuildConfig(ctx, db, appID, WithConfigID(&cfg.ConfigID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ConfigName).To(Equal("release-v2"))
			Expect(got.CodeRepo.DefaultBranch).To(Equal("release-v2"))
			Expect(got.CodeRepo.RepoURL).To(Equal("https://github.com/octocat/hello-world"))
			Expect(got.Creator).To(Equal("bob"))
			Expect(got.Updater).To(Equal("carol"))
		})

		It("should return ErrConfigNotFound for a deleted config", func() {
			cfg := addConfig("release", "release")
			Expect(DeleteBuildConfig(ctx, db, appID, cfg.ConfigID, "bob")).To(Succeed())
			_, err := UpdateBuildConfig(ctx, db, cfg.ToBuildConfigWrite(), "carol")
			Expect(err).To(MatchError(ErrConfigNotFound))
		})

		It("should reject a config whose source type differs from the app", func() {
			_, err := UpdateBuildConfig(ctx, db, &BuildConfigWrite{
				AppID: appID, ConfigID: defaultCfg.ConfigID, SourceType: SourceTypePipeline,
				Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "carol")
			Expect(err).To(MatchError(ErrSourceTypeMismatch))
		})
	})

	Context("DeleteBuildConfig", func() {
		It("should soft delete a non-default config", func() {
			cfg := addConfig("release", "release")
			Expect(DeleteBuildConfig(ctx, db, appID, cfg.ConfigID, "carol")).To(Succeed())

			_, err := GetAppBuildConfig(ctx, db, appID, WithConfigID(&cfg.ConfigID))
			Expect(err).To(MatchError(ErrConfigNotFound))
			raw := rawConfig(cfg.ConfigID)
			Expect(raw.Deleted).To(BeTrue())
			Expect(raw.Name).To(Equal("release"))
			Expect(raw.Updater).To(Equal("carol"))

			Expect(DeleteBuildConfig(ctx, db, appID, cfg.ConfigID, "carol")).To(MatchError(ErrConfigNotFound))
		})

		It("should refuse to delete the default config", func() {
			err := DeleteBuildConfig(ctx, db, appID, defaultCfg.ConfigID, "carol")
			Expect(err).To(MatchError(ErrDefaultConfigUndeletable))
			Expect(rawConfig(defaultCfg.ConfigID).Deleted).To(BeFalse())
		})
	})

	Context("SetDefaultBuildConfig", func() {
		It("should switch the default config", func() {
			cfg := addConfig("release", "release")
			Expect(SetDefaultBuildConfig(ctx, db, appID, cfg.ConfigID)).To(Succeed())

			current, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(current.ConfigID).To(Equal(cfg.ConfigID))
			Expect(current.IsDefault).To(BeTrue())
		})

		It("should reject the config that is already the default", func() {
			err := SetDefaultBuildConfig(ctx, db, appID, defaultCfg.ConfigID)
			Expect(err).To(MatchError(ErrConfigAlreadyDefault))
		})

		It("should return ErrConfigNotFound for a deleted config", func() {
			cfg := addConfig("release", "release")
			Expect(DeleteBuildConfig(ctx, db, appID, cfg.ConfigID, "bob")).To(Succeed())
			Expect(SetDefaultBuildConfig(ctx, db, appID, cfg.ConfigID)).To(MatchError(ErrConfigNotFound))
		})
	})

	Context("UpdateBuildSource", func() {
		It("should update only selected branches and preserve the other options", func() {
			dev := addConfig("dev", "develop")
			other := addConfig("other", "stable")
			src, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			src.CodeRepo.RepoAlias = "new"
			branches := map[bson.ObjectID]string{
				defaultCfg.ConfigID: "trunk", dev.ConfigID: "feature/v2",
			}
			changes, err := PrepareBranchUpdates(ctx, db, appID, branches)
			Expect(err).NotTo(HaveOccurred())
			applied, err := UpdateBuildSource(ctx, db, src, changes, "carol")
			Expect(err).NotTo(HaveOccurred())
			Expect(applied).To(Equal(changes))
			retry, err := PrepareBranchUpdates(ctx, db, appID, branches)
			Expect(err).NotTo(HaveOccurred())
			Expect(retry).To(BeEmpty())
			got, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.CodeRepo.RepoAlias).To(Equal("new"))
			Expect(got.CodeRepo.DefaultBranch).To(Equal("trunk"))
			Expect(got.TagConfig).To(Equal(defaultCfg.TagConfig))
			Expect(rawConfig(dev.ConfigID).CodeRepoBuild.DefaultBranch).To(Equal("feature/v2"))
			Expect(rawConfig(dev.ConfigID).Updater).To(Equal("carol"))
			Expect(rawConfig(other.ConfigID).CodeRepoBuild.DefaultBranch).To(Equal("stable"))
			Expect(rawConfig(other.ConfigID).Updater).To(Equal("bob"))
		})

		It("should reject deleted and foreign configs before writing", func() {
			dev := addConfig("dev", "develop")
			Expect(DeleteBuildConfig(ctx, db, appID, dev.ConfigID, "bob")).To(Succeed())
			foreign := codeRepoConfig(appID+"-other", "main")
			Expect(CreateAppBuildConfig(ctx, db, foreign, "alice")).To(Succeed())
			for _, id := range []bson.ObjectID{dev.ConfigID, foreign.ConfigID, bson.NewObjectID()} {
				_, err := PrepareBranchUpdates(ctx, db, appID, map[bson.ObjectID]string{
					defaultCfg.ConfigID: "trunk", id: "trunk",
				})
				Expect(err).To(MatchError(ErrConfigNotFound))
			}
		})

		It("should reject a stale source before writing branches", func() {
			src, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			changes, err := PrepareBranchUpdates(
				ctx,
				db,
				appID,
				map[bson.ObjectID]string{defaultCfg.ConfigID: "trunk"},
			)
			Expect(err).NotTo(HaveOccurred())
			src.UpdatedAt = src.UpdatedAt.AddDate(0, 0, -1)
			src.CodeRepo.RepoAlias = "new"
			applied, err := UpdateBuildSource(ctx, db, src, changes, "carol")
			Expect(err).To(MatchError(ErrBuildSourceConflict))
			Expect(applied).To(BeEmpty())
			got, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.CodeRepo.RepoAlias).To(Equal("octocat/hello-world"))
			Expect(got.CodeRepo.DefaultBranch).To(Equal("main"))
			Expect(got.Updater).To(Equal("alice"))
		})

		It("should retry only outstanding changes after a concurrent branch edit", func() {
			dev := addConfig("dev", "develop")
			src, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			src.CodeRepo.RepoAlias = "new"
			branches := map[bson.ObjectID]string{defaultCfg.ConfigID: "trunk", dev.ConfigID: "trunk"}
			changes, err := PrepareBranchUpdates(ctx, db, appID, branches)
			Expect(err).NotTo(HaveOccurred())
			Expect(changes).To(HaveLen(2))
			Expect(store.Of(db, BuildConfigMeta).Update(ctx, bson.M{"codeRepo.defaultBranch": "hotfix"},
				store.ByID(changes[1].ConfigID))).To(Succeed())
			applied, err := UpdateBuildSource(ctx, db, src, changes, "carol")
			Expect(err).To(MatchError(ErrBuildSourceConflict))
			Expect(applied).To(Equal(changes[:1]))
			Expect(rawConfig(changes[1].ConfigID).CodeRepoBuild.DefaultBranch).To(Equal("hotfix"))
			current, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(current.CodeRepo.RepoAlias).To(Equal("octocat/hello-world"))
			retry, err := PrepareBranchUpdates(ctx, db, appID, branches)
			Expect(err).NotTo(HaveOccurred())
			Expect(retry).To(Equal([]BranchUpdate{{ConfigID: changes[1].ConfigID, Before: "hotfix", After: "trunk"}}))
			applied, err = UpdateBuildSource(ctx, db, src, retry, "carol")
			Expect(err).NotTo(HaveOccurred())
			Expect(applied).To(Equal(retry))
		})

		It("should change the code repository of all configs", func() {
			cfg := addConfig("release", "release")
			applied, err := UpdateBuildSource(ctx, db, &BuildSource{
				AppID: appID, SourceType: SourceTypeCodeRepository,
				CodeRepo: &CodeRepo{
					Type:      RepositoryTypeTGit,
					RepoAlias: "octocat/new",
					RepoURL:   "https://github.com/octocat/new",
				},
			}, nil, "carol")
			Expect(err).NotTo(HaveOccurred())
			Expect(applied).To(BeEmpty())

			cfgs, err := ListAppBuildConfigs(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfgs).To(HaveLen(2))
			for _, c := range cfgs {
				Expect(c.CodeRepo.RepoURL).To(Equal("https://github.com/octocat/new"))
			}
			got, err := GetAppBuildConfig(ctx, db, appID, WithConfigID(&cfg.ConfigID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.CodeRepo.DefaultBranch).To(Equal("release"))
		})

		It("should reject a different source type", func() {
			_, err := UpdateBuildSource(ctx, db, &BuildSource{
				AppID: appID, SourceType: SourceTypePipeline, PipelineID: "p-1",
			}, nil, "carol")
			Expect(err).To(MatchError(ErrSourceTypeMismatch))
		})
	})

	Context("switchBuildSource", func() {
		It("should delete all configs and create a new default config when switching to pipeline", func() {
			other := addConfig("release", "release")

			cfg, err := switchBuildSource(ctx, db, &SwitchBuildSourceWrite{
				AppID: appID, SourceType: SourceTypePipeline, TagConfig: TagConfig{Type: VersionTypeCustom},
				Pipeline: &PipelineConfig{PipelineID: "p-1", Params: map[string]string{"k": "v"}},
			}, "carol")
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.ConfigID).NotTo(Equal(defaultCfg.ConfigID))
			Expect(cfg.ConfigName).To(Equal(DefaultConfigName))

			cfgs, err := ListAppBuildConfigs(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfgs).To(HaveLen(1))
			got := cfgs[0]
			Expect(got.ConfigID).To(Equal(cfg.ConfigID))
			Expect(got.ConfigName).To(Equal(DefaultConfigName))
			Expect(got.IsDefault).To(BeTrue())
			Expect(got.SourceType).To(Equal(SourceTypePipeline))
			Expect(got.TagConfig.Type).To(Equal(VersionTypeCustom))
			Expect(got.Pipeline).To(Equal(&PipelineConfig{PipelineID: "p-1", Params: map[string]string{"k": "v"}}))
			Expect(got.CodeRepo).To(BeNil())
			Expect(got.Creator).To(Equal("carol"))
			src, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(src.PipelineID).To(Equal("p-1"))
			Expect(src.DefaultConfigID).To(Equal(&cfg.ConfigID))

			for _, id := range []bson.ObjectID{defaultCfg.ConfigID, other.ConfigID} {
				raw := rawConfig(id)
				Expect(raw.Deleted).To(BeTrue())
				Expect(raw.Updater).To(Equal("carol"))
			}
		})

		It("should create a new default config when switching back to code repository", func() {
			pipelineCfg, err := switchBuildSource(ctx, db, &SwitchBuildSourceWrite{
				AppID: appID, SourceType: SourceTypePipeline, Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "carol")
			Expect(err).NotTo(HaveOccurred())

			cfg, err := switchBuildSource(
				ctx,
				db,
				switchBuildSourceWriteFromApp(codeRepoConfig(appID, "develop")),
				"dave",
			)
			Expect(err).NotTo(HaveOccurred())

			got, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ConfigID).NotTo(BeElementOf(defaultCfg.ConfigID, pipelineCfg.ConfigID))
			Expect(got.ConfigID).To(Equal(cfg.ConfigID))
			Expect(got.SourceType).To(Equal(SourceTypeCodeRepository))
			Expect(got.CodeRepo.DefaultBranch).To(Equal("develop"))
			Expect(got.Pipeline).To(BeNil())
			src, err := GetBuildSource(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(src.PipelineID).To(BeEmpty())
		})

		It("should succeed even if the default config is missing", func() {
			Expect(store.Of(db, BuildSourceMeta).Update(
				ctx, &BuildSource{}, store.UpdateSelected("defaultConfigID"), ByApp(appID),
			)).To(Succeed())

			cfg, err := switchBuildSource(ctx, db, &SwitchBuildSourceWrite{
				AppID: appID, SourceType: SourceTypePipeline, Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}, "carol")
			Expect(err).NotTo(HaveOccurred())
			got, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ConfigID).To(Equal(cfg.ConfigID))
		})

		It("should reject an unchanged source type", func() {
			_, err := switchBuildSource(ctx, db, switchBuildSourceWriteFromApp(codeRepoConfig(appID, "main")), "carol")
			Expect(err).To(MatchError(ErrSourceTypeMismatch))
		})

		It("should finish an interrupted switch when the source type already matches", func() {
			tempID := bson.NewObjectID()
			Expect(store.Of(db, BuildConfigMeta).Create(ctx, &BuildConfig{
				ID: tempID, AppID: appID, Name: switchConfigTempName(tempID),
				CodeRepoBuild: &CodeRepoBuildConfig{DefaultBranch: "switching"},
				Creator:       "carol", Updater: "carol",
			})).To(Succeed())
			Expect(store.Of(db, BuildSourceMeta).Update(
				ctx,
				&BuildSource{
					SourceType: SourceTypePipeline, PipelineID: "p-switch", DefaultConfigID: &tempID,
				},
				store.UpdateSelected("sourceType", "codeRepo", "pipelineID", "defaultConfigID"),
				ByApp(appID),
			)).To(Succeed())

			cfg, err := switchBuildSource(ctx, db, &SwitchBuildSourceWrite{
				AppID: appID, SourceType: SourceTypePipeline, Pipeline: &PipelineConfig{PipelineID: "p-ignored"},
			}, "dave")
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.ConfigID).To(Equal(tempID))
			Expect(cfg.ConfigName).To(Equal(DefaultConfigName))
			Expect(cfg.SourceType).To(Equal(SourceTypePipeline))

			Expect(rawConfig(defaultCfg.ConfigID).Deleted).To(BeTrue())
			Expect(rawConfig(tempID).Name).To(Equal(DefaultConfigName))
			Expect(rawConfig(tempID).Deleted).To(BeFalse())
			cfgs, err := ListAppBuildConfigs(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfgs).To(HaveLen(1))
		})
	})

	Context("UpdateAppBuildConfig", func() {
		It("should replace all configs with a new default config when the source type changes", func() {
			other := addConfig("release", "release")
			cfg := &AppBuildConfig{
				AppID: appID, ConfigID: defaultCfg.ConfigID, SourceType: SourceTypePipeline,
				Pipeline: &PipelineConfig{PipelineID: "p-1"},
			}
			Expect(UpdateAppBuildConfig(ctx, db, cfg, "carol")).To(Succeed())

			Expect(rawConfig(defaultCfg.ConfigID).Deleted).To(BeTrue())
			Expect(rawConfig(other.ConfigID).Deleted).To(BeTrue())
			cfgs, err := ListAppBuildConfigs(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfgs).To(HaveLen(1))
			Expect(cfgs[0].ConfigID).To(Equal(cfg.ConfigID))
			Expect(cfgs[0].ConfigID).NotTo(Equal(defaultCfg.ConfigID))
		})

		It("should change the pipeline and its params together", func() {
			switched, err := switchBuildSource(ctx, db, &SwitchBuildSourceWrite{
				AppID: appID, SourceType: SourceTypePipeline,
				Pipeline: &PipelineConfig{PipelineID: "p-1", Params: map[string]string{"a": "1"}},
			}, "carol")
			Expect(err).NotTo(HaveOccurred())

			Expect(UpdateAppBuildConfig(ctx, db, &AppBuildConfig{
				AppID: appID, ConfigID: switched.ConfigID, SourceType: SourceTypePipeline,
				Pipeline: &PipelineConfig{PipelineID: "p-2", Params: map[string]string{"b": "2"}},
			}, "dave")).To(Succeed())

			got, err := GetAppBuildConfig(ctx, db, appID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ConfigID).To(Equal(switched.ConfigID))
			Expect(got.Pipeline).To(Equal(&PipelineConfig{PipelineID: "p-2", Params: map[string]string{"b": "2"}}))
		})

		It("should keep the other configs when the source type is unchanged", func() {
			other := addConfig("release", "release")
			Expect(UpdateAppBuildConfig(ctx, db, codeRepoConfigWithID(appID, defaultCfg.ConfigID), "carol")).
				To(Succeed())
			Expect(rawConfig(other.ConfigID).Deleted).To(BeFalse())
		})
	})

	Describe("ListBuildConfigNames", func() {
		It("should return names including soft-deleted configs and ignore nil or zero ids", func() {
			other := addConfig("release", "release")
			Expect(DeleteBuildConfig(ctx, db, appID, other.ConfigID, "bob")).To(Succeed())

			zero := bson.NilObjectID
			empty, err := ListBuildConfigNames(ctx, db, appID, []*bson.ObjectID{nil, &zero})
			Expect(err).NotTo(HaveOccurred())
			Expect(empty).To(BeEmpty())

			names, err := ListBuildConfigNames(ctx, db, appID, []*bson.ObjectID{
				nil, &zero, &defaultCfg.ConfigID, &other.ConfigID, &other.ConfigID,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(names).To(Equal(BuildConfigNames{
				defaultCfg.ConfigID: defaultCfg.ConfigName,
				other.ConfigID:      "release",
			}))
			Expect(names.NameOf(nil)).To(BeEmpty())
			Expect(names.NameOf(&zero)).To(BeEmpty())
			Expect(names.NameOf(&defaultCfg.ConfigID)).To(Equal(defaultCfg.ConfigName))
			Expect(names.NameOf(&other.ConfigID)).To(Equal("release"))
		})
	})
})

func codeRepoConfigWithID(appID string, id bson.ObjectID) *AppBuildConfig {
	return &AppBuildConfig{
		AppID:      appID,
		ConfigID:   id,
		SourceType: SourceTypeCodeRepository,
		CodeRepo: &CodeRepoConfig{
			CodeRepo:            CodeRepo{Type: RepositoryTypeTGit, RepoURL: "https://github.com/octocat/hello-world"},
			CodeRepoBuildConfig: CodeRepoBuildConfig{DefaultBranch: "main"},
		},
	}
}
