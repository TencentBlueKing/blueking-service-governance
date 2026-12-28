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
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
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
			Type:        bkmsapp.AppTypeBKMSApp,
			Framework:   appruntime.FrameworkTRPC,
			Language:    appmodel.LanguageGo,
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
		app.Language = appmodel.LanguageCpp

		err := buildService.validateBeforeBuild(ctx, app, cfg)

		Expect(err).To(MatchError(ContainSubstring("platformBuild: unsupported_stack")))
	})

	DescribeTable("accepts python platform build without builder image",
		func(framework string) {
			app.Type = bkmsapp.AppTypeBKMSApp
			app.Framework = framework
			app.Language = appruntime.LanguagePython
			cfg.CodeRepo.PlatformBuildConfig.BuilderImage = ""
			cfg.CodeRepo.PlatformBuildConfig.RunnerImage = "python:3.12"
			// 带上自定义镜像判定器，确认空构建镜像不会在凭证判定时被当成非法引用解析
			buildService.customImageChecker = &stubCustomChecker{}
			mockey.Mock((*workloadruntime.ImageReferenceValidator).ValidateTaggedReference).
				Return(&workloadruntime.ImageReference{Name: "python", Tag: "3.12"}, nil).Build()

			Expect(buildService.validateBeforeBuild(ctx, app, cfg)).To(Succeed())
		},
		Entry("blank", appruntime.FrameworkBlank),
		Entry("trpc", appruntime.FrameworkTRPC),
	)

	It("should reject platform generated Dockerfile build for non-TRPC app types", func() {
		app.Framework = appruntime.FrameworkTAF
		app.Language = appruntime.LanguageCpp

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
			Type:        bkmsapp.AppTypeBKMSApp,
			Framework:   appruntime.FrameworkTRPC,
			Language:    appmodel.LanguageGo,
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

var _ = Describe("Service build config selection", func() {
	var (
		ctx          context.Context
		db           *mongo.Database
		app          *bkmsapp.Application
		otherAppID   string
		buildService *Service
		defaultCfg   *imagebuild.AppBuildConfig
		releaseCfg   *imagebuild.AppBuildConfig
		deletedCfg   *imagebuild.AppBuildConfig
		otherAppCfg  *imagebuild.AppBuildConfig
	)

	BeforeEach(func() {
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		db = testutil.NewDB(GinkgoT())
		app = &bkmsapp.Application{
			ID:          "test-app-" + stringx.Random(6),
			Name:        "test-app",
			WorkspaceID: "test-workspace",
			Type:        bkmsapp.AppTypeBKMSApp,
			Framework:   appruntime.FrameworkTRPC,
			Language:    appmodel.LanguageGo,
		}
		otherAppID = "other-app-" + stringx.Random(6)
		buildService = &Service{db: db}

		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepo: imagebuild.CodeRepo{RepoAlias: "demo/repo"},
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModeRepositoryDockerfile,
				},
			},
		}, "alice")).To(Succeed())
		var err error
		defaultCfg, err = imagebuild.GetAppBuildConfig(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())

		releaseCfg, err = imagebuild.CreateBuildConfig(ctx, db, &imagebuild.BuildConfigWrite{
			AppID: app.ID, ConfigName: "release", SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModeRepositoryDockerfile,
				},
			},
		}, "alice")
		Expect(err).NotTo(HaveOccurred())

		deletedCfg, err = imagebuild.CreateBuildConfig(ctx, db, &imagebuild.BuildConfigWrite{
			AppID: app.ID, ConfigName: "deleted", SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					ImageBuildMode: imagebuild.ImageBuildModeRepositoryDockerfile,
				},
			},
		}, "alice")
		Expect(err).NotTo(HaveOccurred())
		Expect(imagebuild.DeleteBuildConfig(ctx, db, app.ID, deletedCfg.ConfigID, "alice")).To(Succeed())

		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      otherAppID,
			SourceType: imagebuild.SourceTypePipeline,
			Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-other"},
		}, "alice")).To(Succeed())
		otherAppCfg, err = imagebuild.GetAppBuildConfig(ctx, db, otherAppID)
		Expect(err).NotTo(HaveOccurred())

		mockey.Mock(imagebuild.ExecuteBKCIPipelineBuild).To(func(
			_ context.Context, _ *mongo.Database, _ *bkmsapp.Application, cfg *imagebuild.AppBuildConfig, _ revision.CodeRevision, imageTag string,
		) (*bkciapi.PipelineBuildState, map[string]string, error) {
			return &bkciapi.PipelineBuildState{
					PipelineID: "p-" + cfg.ConfigID.Hex(),
					BuildID:    "b-" + stringx.Random(6),
				}, map[string]string{
					pipelineparam.ImageRegistry: "ccr.ccs.tencentyun.com",
					pipelineparam.ImageName:     "demo/app",
					pipelineparam.ImageTag:      imageTag,
				}, nil
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
		Expect(imagebuild.DeleteAppBuildConfigs(ctx, db, app.ID)).To(Succeed())
		Expect(imagebuild.DeleteAppBuildConfigs(ctx, db, otherAppID)).To(Succeed())
	})

	It("uses default or specified build config and records buildConfigID", func() {
		rev := revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}
		records := store.Of(db, imagebuild.RecordMeta)

		resDefault, err := buildService.Build(ctx, app, rev, "v1", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(resDefault.BuildConfigName).To(Equal(defaultCfg.ConfigName))
		Expect(resDefault.Record.BuildConfigID).To(Equal(&defaultCfg.ConfigID))
		storedDefault, err := records.Get(ctx, imagebuild.ByBuild(app.ID, resDefault.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(storedDefault.BuildConfigID).To(Equal(&defaultCfg.ConfigID))

		resRelease, err := buildService.Build(ctx, app, rev, "v2", releaseCfg.ConfigID.Hex())
		Expect(err).NotTo(HaveOccurred())
		Expect(resRelease.BuildConfigName).To(Equal(releaseCfg.ConfigName))
		Expect(resRelease.Record.BuildConfigID).To(Equal(&releaseCfg.ConfigID))
		storedRelease, err := records.Get(ctx, imagebuild.ByBuild(app.ID, resRelease.Record.BuildID))
		Expect(err).NotTo(HaveOccurred())
		Expect(storedRelease.BuildConfigID).To(Equal(&releaseCfg.ConfigID))
	})

	It("rejects invalid, missing, deleted, or cross-app buildConfigID", func() {
		rev := revision.CodeRevision{Type: revision.TypeBranch, Value: "main"}

		cases := []struct {
			configID string
			wantErr  error
		}{
			{configID: "not-a-hex", wantErr: imagebuild.ErrInvalidBuildConfigID},
			{configID: bson.NewObjectID().Hex(), wantErr: imagebuild.ErrConfigNotFound},
			{configID: deletedCfg.ConfigID.Hex(), wantErr: imagebuild.ErrConfigNotFound},
			{configID: otherAppCfg.ConfigID.Hex(), wantErr: imagebuild.ErrConfigNotFound},
		}
		for _, tc := range cases {
			_, err := buildService.Build(ctx, app, rev, "v1", tc.configID)
			Expect(errors.Is(err, tc.wantErr)).To(BeTrue(), "configID=%s err=%v", tc.configID, err)
		}
	})
})
