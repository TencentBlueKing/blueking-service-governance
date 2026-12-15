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

package handler

import (
	stdErrors "errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
)

func apiErrCode(err error) bkerrs.ErrCode {
	var apiErr *bkerrs.Error
	ExpectWithOffset(1, stdErrors.As(err, &apiErr)).To(BeTrue(), "expected a bkerrs.Error, got %v", err)
	return apiErr.Code()
}

var _ = Describe("appBuildConfigFromContent", func() {
	codeRepoSource := &imagebuild.BuildSource{
		AppID:      "demo-app",
		SourceType: imagebuild.SourceTypeCodeRepository,
		CodeRepo: &imagebuild.CodeRepo{
			Type:      imagebuild.RepositoryTypeTGit,
			RepoAlias: "demo",
			RepoURL:   "https://git.example.com/demo",
		},
	}

	It("combines the code repository of the source with the build options", func() {
		cfg, err := appBuildConfigFromContent(codeRepoSource, buildserializer.BuildConfigContentInput{
			TagConfig: &buildserializer.TagConfigInput{Type: string(imagebuild.VersionTypeSemver)},
			CodeRepo: &buildserializer.RepositoryBuildOptionsInput{
				DefaultBranch: "release",
				SourceDir:     "cmd/server",
			},
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.AppID).To(Equal("demo-app"))
		Expect(cfg.SourceType).To(Equal(imagebuild.SourceTypeCodeRepository))
		Expect(cfg.TagConfig.Type).To(Equal(imagebuild.VersionTypeSemver))
		Expect(cfg.CodeRepo.RepoURL).To(Equal("https://git.example.com/demo"))
		Expect(cfg.CodeRepo.DefaultBranch).To(Equal("release"))
		Expect(cfg.CodeRepo.SourceDir).To(Equal("cmd/server"))
		Expect(cfg.CodeRepo.ImageBuildMode).To(Equal(imagebuild.ImageBuildModeRepositoryDockerfile))
		Expect(cfg.Pipeline).To(BeNil())
	})

	It("requires build options for code repository sources", func() {
		_, err := appBuildConfigFromContent(codeRepoSource, buildserializer.BuildConfigContentInput{})
		Expect(apiErrCode(err)).To(Equal(bkerrs.ErrCodeInvalidArgument))
	})

	It("rejects invalid build options", func() {
		_, err := appBuildConfigFromContent(codeRepoSource, buildserializer.BuildConfigContentInput{
			CodeRepo: &buildserializer.RepositoryBuildOptionsInput{DefaultBranch: "main", SourceDir: "../escape"},
		})
		Expect(apiErrCode(err)).To(Equal(bkerrs.ErrCodeInvalidArgument))
	})

	DescribeTable("rejects sources other than code repository",
		func(sourceType imagebuild.SourceType) {
			src := &imagebuild.BuildSource{AppID: "demo-app", SourceType: sourceType, PipelineID: "p-1"}
			_, err := appBuildConfigFromContent(src, buildserializer.BuildConfigContentInput{})
			Expect(apiErrCode(err)).To(Equal(bkerrs.ErrCodeInvalidRequest))
		},
		Entry("pipeline", imagebuild.SourceTypePipeline),
		Entry("image registry", imagebuild.SourceTypeImageRegistry),
	)
})

var _ = Describe("buildSourceFromInput", func() {
	It("converts the code repository", func() {
		src, err := buildSourceFromInput("demo-app", buildserializer.UpdateBuildSourceInput{
			CodeRepo: &buildserializer.CodeRepoInput{
				Type:      string(imagebuild.RepositoryTypeTGit),
				RepoAlias: "demo",
				RepoURL:   "https://git.example.com/demo",
			},
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(src.AppID).To(Equal("demo-app"))
		Expect(src.SourceType).To(Equal(imagebuild.SourceTypeCodeRepository))
		Expect(src.CodeRepo.RepoURL).To(Equal("https://git.example.com/demo"))
	})
})

var _ = Describe("buildConfigRules", func() {
	DescribeTable("maps store errors to API errors",
		func(target error, code bkerrs.ErrCode) {
			err := bkerrs.Match(errors.Wrap(target, "store"), buildConfigRules)
			Expect(apiErrCode(err)).To(Equal(code))
		},
		Entry("not found", imagebuild.ErrConfigNotFound, bkerrs.ErrCodeNotFound),
		Entry("multiple configs unsupported", imagebuild.ErrMultipleConfigsUnsupported, bkerrs.ErrCodeInvalidRequest),
		Entry("default undeletable", imagebuild.ErrDefaultConfigUndeletable, bkerrs.ErrCodeInvalidRequest),
		Entry("already default", imagebuild.ErrConfigAlreadyDefault, bkerrs.ErrCodeInvalidRequest),
		Entry("source type mismatch", imagebuild.ErrSourceTypeMismatch, bkerrs.ErrCodeInvalidRequest),
	)
})
