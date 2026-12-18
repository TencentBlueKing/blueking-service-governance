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
	"fmt"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkciapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/customruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
)

var _ = Describe("Service build validation", func() {
	var (
		ctx          context.Context
		app          *bkmsapp.Application
		cfg          *imagebuild.AppBuildConfig
		oldConfig    *config.Config
		buildService *Service
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		oldConfig = config.G
		config.G = &config.Config{}
		config.G.ImageBuild.ToolchainBaseURL = "https://bkrepo.example.com/image-build-toolchain"
		app = &bkmsapp.Application{
			ID:          "test-app",
			Name:        "test-app",
			WorkspaceID: "test-workspace",
			Type:        bkmsapp.AppTypeTRPC,
			TrpcSpec:    &bkmsapp.TrpcSpec{Language: appmodel.LanguageGo},
		}
		cfg = &imagebuild.AppBuildConfig{
			SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModePlatform,
					PlatformBuildConfig: &imagebuild.PlatformBuildConfig{
						BuilderImage: "golang:1.24",
						RunnerImage:  "debian:12",
					},
				},
			},
		}
		buildService = &Service{imageReferenceValidator: &workloadruntime.ImageReferenceValidator{}}
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		config.G = oldConfig
	})

	It("should validate platform generated Dockerfile build before start", func() {
		mockey.Mock(ValidatePlatformBuildImages).Return(nil).Build()

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).NotTo(HaveOccurred())
	})

	It("should reject platform generated Dockerfile build without toolchain base URL", func() {
		config.G.ImageBuild.ToolchainBaseURL = ""

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).To(MatchError(ContainSubstring("imageBuild.toolchainBaseURL is required")))
	})

	It("should reject platform generated Dockerfile build for TRPC cpp applications", func() {
		app.TrpcSpec.Language = appmodel.LanguageCpp

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).To(MatchError(ContainSubstring("platformBuild: unsupported_stack")))
	})

	It("should accept python platform build without builder image", func() {
		app.Type = bkmsapp.AppTypeBKMSApp
		app.Framework = appruntime.FrameworkBlank
		app.Language = appruntime.LanguagePython
		app.TrpcSpec = nil
		cfg.CodeRepo.PlatformBuildConfig.BuilderImage = ""
		cfg.CodeRepo.PlatformBuildConfig.RunnerImage = "python:3.12"
		// 带上自定义镜像判定器，确认空构建镜像不会在凭证判定时被当成非法引用解析
		buildService.customImageChecker = &stubCustomChecker{}
		mockey.Mock((*workloadruntime.ImageReferenceValidator).ValidateTaggedReference).
			Return(&workloadruntime.ImageReference{Name: "python", Tag: "3.12"}, nil).Build()

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).NotTo(HaveOccurred())
	})

	It("should reject platform generated Dockerfile build for non-TRPC app types", func() {
		app.Type = bkmsapp.AppTypeTAF
		app.TrpcSpec = nil

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).To(MatchError(ContainSubstring("platformBuild: unsupported_stack")))
	})

	It("should wrap image validation errors", func() {
		mockey.Mock(ValidatePlatformBuildImages).Return(errors.New("runtime image unavailable")).Build()

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).To(MatchError(ContainSubstring("validate platform generated Dockerfile build images")))
	})

	It("should skip repository Dockerfile mode", func() {
		cfg.CodeRepo.ImageBuildMode = imagebuild.ImageBuildModeRepositoryDockerfile
		cfg.CodeRepo.PlatformBuildConfig = nil

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).NotTo(HaveOccurred())
	})

	// validateBeforeBuild 用 pkg/errors 逐层包装校验错误，handler 依赖包装后仍能用 errors.Is
	// 区分「镜像填错」与「镜像源故障」来选 HTTP 错误码，因此断言真实调用链上的归因没有丢
	DescribeTable("keeps the failure attribution through the wrap chain",
		func(validateErr error, wantReferenceInvalid, wantRegistryFailure bool) {
			const (
				customImageName = "docker.bkrepo.example.com/demo/repo/my-golang"
				customImage     = customImageName + ":1.0"
			)
			cfg.CodeRepo.PlatformBuildConfig.BuilderImage = customImage
			buildService.customImageChecker = &stubCustomChecker{
				matches:      map[string]bool{customImageName: true},
				validateErrs: map[string]error{customImage: validateErr},
			}

			err := buildService.validateBeforeBuild(ctx, app, cfg)

			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError(ContainSubstring("validate platform generated Dockerfile build images")))
			Expect(IsImageReferenceInvalid(err)).To(Equal(wantReferenceInvalid))
			Expect(IsImageRegistryFailure(err)).To(Equal(wantRegistryFailure))
		},
		Entry("image name not found is a user input problem",
			customruntime.ErrImageNameNotFound, true, false),
		Entry("image tag not found is a user input problem",
			customruntime.ErrImageTagNotFound, true, false),
		Entry("registry auth failure is not attributable to the user",
			customruntime.ErrRegistryAccessDenied, false, true),
		Entry("registry unreachable is not attributable to the user",
			customruntime.ErrRegistryAccessFailed, false, true),
	)

	Describe("custom image credential precheck", func() {
		const (
			customImageName = "docker.bkrepo.example.com/demo/repo/my-golang"
			customImage     = customImageName + ":1.0"
		)

		BeforeEach(func() {
			mockey.Mock(ValidatePlatformBuildImages).Return(nil).Build()
			cfg.CodeRepo.PlatformBuildConfig.BuilderImage = customImage
			buildService.customImageChecker = &stubCustomChecker{
				matches: map[string]bool{customImageName: true},
			}
		})

		It("rejects custom image build when bkCICredentialID is missing", func() {
			mockey.Mock(workspace.GetWorkspaceImageRegistry).Return(&registry.ImageRegistry{
				Registry: "docker.bkrepo.example.com/demo/repo",
				Username: "robot",
			}, nil).Build()

			err := buildService.validateBeforeBuild(ctx, app, cfg)

			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError(ContainSubstring("complete workspace image registry setup")))
			Expect(errors.Is(err, ErrWorkspaceImageCredentialMissing)).To(BeTrue())
		})

		It("allows custom image build when bkCICredentialID exists", func() {
			mockey.Mock(workspace.GetWorkspaceImageRegistry).Return(&registry.ImageRegistry{
				Registry:         "docker.bkrepo.example.com/demo/repo",
				Username:         "robot",
				BkCICredentialID: "cred-123",
			}, nil).Build()

			err := buildService.validateBeforeBuild(ctx, app, cfg)

			Expect(err).NotTo(HaveOccurred())
		})

		It("does not block official images when bkCICredentialID is missing", func() {
			cfg.CodeRepo.PlatformBuildConfig.BuilderImage = "golang:1.24"
			cfg.CodeRepo.PlatformBuildConfig.RunnerImage = "debian:12"
			buildService.customImageChecker = &stubCustomChecker{matches: map[string]bool{}}

			err := buildService.validateBeforeBuild(ctx, app, cfg)

			Expect(err).NotTo(HaveOccurred())
		})
	})
})

var _ = Describe("Service build revision check", func() {
	var (
		ctx          context.Context
		db           *mongo.Database
		app          *bkmsapp.Application
		buildService *Service
		// executed 记录是否走到了蓝盾构建，用于确认空修订在调用外部依赖前就被拦下
		executed bool
	)

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())

		ctx = testutil.NewDefaultTenantContext()
		app = &bkmsapp.Application{
			ID:          "test-app-" + stringx.Random(6),
			Name:        "test-app",
			WorkspaceID: "test-workspace",
			Type:        bkmsapp.AppTypeTRPC,
		}
		buildService = &Service{db: db}

		executed = false
		mockey.Mock(imagebuild.ExecuteBKCIPipelineBuild).To(func(
			context.Context, *mongo.Database, *bkmsapp.Application, *imagebuild.AppBuildConfig, revision.CodeRevision, string,
		) (*bkciapi.PipelineBuildState, map[string]string, error) {
			executed = true
			return nil, nil, errors.New("stop at bkci")
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		Expect(imagebuild.DeleteAppBuildConfigs(ctx, db, app.ID)).To(Succeed())
	})

	It("rejects empty revision when building from code repository", func() {
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepo: imagebuild.CodeRepo{
					RepoAlias: "demo/repo",
				},
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModeRepositoryDockerfile,
				},
			},
		}, "")).To(Succeed())

		_, err := buildService.Build(ctx, app, revision.CodeRevision{Type: revision.TypeBranch}, "v1", "")

		Expect(errors.Is(err, revision.ErrRequired)).To(BeTrue())
		Expect(executed).To(BeFalse())
	})

	It("allows empty revision when building from custom pipeline", func() {
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypePipeline,
			Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-1"},
		}, "")).To(Succeed())

		_, err := buildService.Build(ctx, app, revision.CodeRevision{Type: revision.TypeBranch}, "v1", "")

		Expect(errors.Is(err, revision.ErrRequired)).To(BeFalse())
		Expect(err).To(MatchError(ContainSubstring("stop at bkci")))
		Expect(executed).To(BeTrue())
	})
})

var _ = Describe("Service.Build", func() {
	var (
		ctx          context.Context
		db           *mongo.Database
		app          *bkmsapp.Application
		buildService *Service
		defaultCfg   *imagebuild.AppBuildConfig
	)

	BeforeEach(func() {
		db = testutil.NewDB(GinkgoT())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		appStore := testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		app, _ = dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{AppStore: appStore}, nil)
		buildService = &Service{db: db}

		current, err := imagebuild.GetAppBuildConfig(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx,
			&imagebuild.BuildConfig{Name: "build"},
			store.UpdateSelected("name"),
			imagebuild.ByApp(app.ID),
			store.ByID(current.ConfigID),
		)).To(Succeed())
		defaultCfg, err = imagebuild.GetAppBuildConfig(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(defaultCfg.ConfigName).To(Equal("build"))
		Expect(defaultCfg.ConfigID.IsZero()).To(BeFalse())

		buildSeq := 0
		mockey.Mock(imagebuild.ExecuteBKCIPipelineBuild).To(func(
			context.Context, *mongo.Database, *bkmsapp.Application, *imagebuild.AppBuildConfig,
			revision.CodeRevision, string,
		) (*bkciapi.PipelineBuildState, map[string]string, error) {
			buildSeq++
			return &bkciapi.PipelineBuildState{
					PipelineID: "p-walking",
					BuildID:    fmt.Sprintf("b-walking-%d", buildSeq),
					Status:     "RUNNING",
				}, map[string]string{
					pipelineparam.ImageRegistry: "registry.example.com",
					pipelineparam.ImageName:     "demo/app",
					pipelineparam.ImageTag:      "v1",
				}, nil
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("stores the default build config id and name when no config id is given", func() {
		result, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", "",
		)
		Expect(err).NotTo(HaveOccurred())

		stored, err := store.Of(db, imagebuild.RecordMeta).Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.BuildConfigID).NotTo(BeNil())
		Expect(*stored.BuildConfigID).To(Equal(defaultCfg.ConfigID))
		Expect(stored.BuildConfigName).To(Equal(defaultCfg.ConfigName))

		output := new(buildserializer.BuildRecordOutputObj).FromModel(*stored)
		Expect(output.BuildConfigID).To(Equal(defaultCfg.ConfigID.Hex()))
		Expect(output.BuildConfigName).To(Equal(defaultCfg.ConfigName))
		Expect(output.BuildConfigID).NotTo(Equal("--"))
		Expect(output.BuildConfigName).NotTo(Equal("--"))
	})

	countRecords := func() int64 {
		n, err := store.Of(db, imagebuild.RecordMeta).Count(ctx, imagebuild.ByApp(app.ID))
		Expect(err).NotTo(HaveOccurred())
		return n
	}

	createTriton := func() *imagebuild.BuildConfig {
		cfg := &imagebuild.BuildConfig{AppID: app.ID, Name: "triton"}
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Create(ctx, cfg)).To(Succeed())
		Expect(cfg.ID.IsZero()).To(BeFalse())
		return cfg
	}

	It("stores the default config when the id is blank", func() {
		result, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", " \t ",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Record.BuildConfigID).NotTo(BeNil())
		Expect(*result.Record.BuildConfigID).To(Equal(defaultCfg.ConfigID))
		Expect(result.Record.BuildConfigName).To(Equal(defaultCfg.ConfigName))
	})

	It("stores the selected config id and the name at build time", func() {
		triton := createTriton()
		result, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", triton.ID.Hex(),
		)
		Expect(err).NotTo(HaveOccurred())

		stored, err := store.Of(db, imagebuild.RecordMeta).Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.BuildConfigID).NotTo(BeNil())
		Expect(*stored.BuildConfigID).To(Equal(triton.ID))
		Expect(stored.BuildConfigName).To(Equal("triton"))
	})

	It("assigns the next app-wide build number when builds use different configs", func() {
		triton := createTriton()
		first, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", "",
		)
		Expect(err).NotTo(HaveOccurred())
		second, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v2", triton.ID.Hex(),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.Record.Num).To(Equal(first.Record.Num + 1))
		Expect(second.Record.AppID).To(Equal(app.ID))
	})

	It("keeps the build-time config name after the config is renamed and soft deleted", func() {
		triton := createTriton()
		result, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", triton.ID.Hex(),
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx, &imagebuild.BuildConfig{Name: "triton-v2", Deleted: true},
			store.UpdateSelected("name", "deleted"),
			imagebuild.ByApp(app.ID), store.ByID(triton.ID),
		)).To(Succeed())

		stored, err := store.Of(db, imagebuild.RecordMeta).Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(*stored.BuildConfigID).To(Equal(triton.ID))
		Expect(stored.BuildConfigName).To(Equal("triton"))
	})

	rejectBuild := func(configID string, want error) {
		before := countRecords()
		_, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", configID,
		)
		Expect(err).To(MatchError(want))
		Expect(countRecords()).To(Equal(before))
	}

	It("does not create a build record when the config id is not hex", func() {
		rejectBuild("not-a-hex", imagebuild.ErrInvalidBuildConfigID)
	})

	It("does not create a build record when the config does not exist", func() {
		rejectBuild("507f1f77bcf86cd799439011", imagebuild.ErrConfigNotFound)
	})

	It("does not create a build record when the config is soft deleted", func() {
		triton := createTriton()
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx, &imagebuild.BuildConfig{Deleted: true}, store.UpdateSelected("deleted"),
			imagebuild.ByApp(app.ID), store.ByID(triton.ID),
		)).To(Succeed())
		rejectBuild(triton.ID.Hex(), imagebuild.ErrConfigNotFound)
	})

	It("does not create a build record when the config belongs to another app", func() {
		other := &bkmsapp.Application{
			ID: app.ID + "-other", Name: "other", WorkspaceID: app.WorkspaceID, Type: app.Type,
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID: other.ID, SourceType: imagebuild.SourceTypePipeline,
			Pipeline: &imagebuild.PipelineConfig{PipelineID: "p-other"},
		}, "tester")).To(Succeed())
		otherCfg, err := imagebuild.GetAppBuildConfig(ctx, db, other.ID)
		Expect(err).NotTo(HaveOccurred())
		rejectBuild(otherCfg.ConfigID.Hex(), imagebuild.ErrConfigNotFound)
	})

	It("does not create a build record when the app has no default config", func() {
		_, err := store.Of(db, imagebuild.BuildSourceMeta).Collection().UpdateOne(
			ctx, bson.M{"appID": app.ID}, bson.M{"$unset": bson.M{"defaultConfigID": ""}},
		)
		Expect(err).NotTo(HaveOccurred())
		rejectBuild("", imagebuild.ErrConfigNotFound)
		rejectBuild("   ", imagebuild.ErrConfigNotFound)
	})

	It("does not rewrite config fields when the record is updated or its digest is written", func() {
		result, err := buildService.Build(
			ctx, app, revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}, "v1", "",
		)
		Expect(err).NotTo(HaveOccurred())
		records := store.Of(db, imagebuild.RecordMeta)
		stored, err := records.Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		originalID := *stored.BuildConfigID
		originalName := stored.BuildConfigName

		stored.Status = imagebuild.StatusSuccess
		stored.BuildConfigName = "mutated"
		stored.BuildConfigID = nil
		Expect(imagebuild.UpdateRecord(ctx, records, stored)).To(Succeed())

		afterUpdate, err := records.Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(afterUpdate.Status).To(Equal(imagebuild.StatusSuccess))
		Expect(afterUpdate.BuildConfigID).NotTo(BeNil())
		Expect(*afterUpdate.BuildConfigID).To(Equal(originalID))
		Expect(afterUpdate.BuildConfigName).To(Equal(originalName))

		Expect(imagebuild.UpdateRecordImageDigest(
			ctx, records, app.ID, result.Record.BuildID, "sha256:abc",
		)).To(Succeed())
		afterDigest, err := records.Get(ctx, imagebuild.ByBuild(app.ID, result.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(afterDigest.ImageDigest).To(Equal("sha256:abc"))
		Expect(*afterDigest.BuildConfigID).To(Equal(originalID))
		Expect(afterDigest.BuildConfigName).To(Equal(originalName))
	})
})
