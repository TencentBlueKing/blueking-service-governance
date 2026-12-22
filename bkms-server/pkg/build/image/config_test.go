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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var _ = Describe("TagConfig.IsAutoGenerateEnabled", func() {
	DescribeTable("detects whether recommended image tag is configured",
		func(cfg TagConfig, want bool) {
			Expect(cfg.IsAutoGenerateEnabled()).To(Equal(want))
		},
		Entry("empty type", TagConfig{}, false),
		Entry("semver", TagConfig{Type: VersionTypeSemver}, true),
		Entry("custom", TagConfig{Type: VersionTypeCustom}, true),
		Entry("unknown type", TagConfig{Type: VersionType("manual")}, false),
	)
})

var _ = Describe("AppBuildConfig.PipelineType", func() {
	DescribeTable("derives the pipeline type from the source",
		func(cfg AppBuildConfig, want string) {
			Expect(cfg.PipelineType()).To(Equal(want))
		},
		Entry("code repository uses the builtin dockerfile pipeline",
			AppBuildConfig{SourceType: SourceTypeCodeRepository}, "dockerfile"),
		Entry("pipeline uses the pipeline ID",
			AppBuildConfig{SourceType: SourceTypePipeline, Pipeline: &PipelineConfig{PipelineID: "p-123"}}, "p-123"),
		Entry("pipeline without pipeline config",
			AppBuildConfig{SourceType: SourceTypePipeline}, ""),
		Entry("image registry builds without pipeline",
			AppBuildConfig{SourceType: SourceTypeImageRegistry}, ""),
	)
})

var _ = Describe("CodeRepoConfig image build mode", func() {
	It("returns repository dockerfile mode for empty config", func() {
		cfg := &CodeRepoConfig{}

		Expect(cfg.EffectiveImageBuildMode()).To(Equal(ImageBuildModeRepositoryDockerfile))
	})

	It("returns platform mode for platform configs", func() {
		cfg := &CodeRepoConfig{CodeRepoBuildConfig: CodeRepoBuildConfig{
			ImageBuildMode: ImageBuildModePlatform,
			PlatformBuildConfig: &PlatformBuildConfig{
				BuilderImage: "golang:1.24",
				RunnerImage:  "debian:12",
				Commands: &BuildCommands{
					Build: []string{"go build -o app ./cmd/server"},
					Start: "./app",
				},
			},
		}}

		Expect(cfg.EffectiveImageBuildMode()).To(Equal(ImageBuildModePlatform))
	})

	It("infers platform mode when platform build config exists", func() {
		cfg := &CodeRepoConfig{CodeRepoBuildConfig: CodeRepoBuildConfig{
			PlatformBuildConfig: &PlatformBuildConfig{
				BuilderImage: "golang:1.24",
				RunnerImage:  "debian:12",
			},
		}}

		Expect(cfg.EffectiveImageBuildMode()).To(Equal(ImageBuildModePlatform))
	})
})

var _ = Describe("CodeRepoConfig.ValidateDockerBuildArgs", func() {
	It("accepts nil config and empty args", func() {
		var nilCfg *CodeRepoConfig
		Expect(nilCfg.ValidateDockerBuildArgs()).To(Succeed())
		Expect(nilCfg.EffectiveImageBuildMode()).To(Equal(ImageBuildModeRepositoryDockerfile))
		Expect((&CodeRepoConfig{}).ValidateDockerBuildArgs()).To(Succeed())
	})

	It("accepts values with spaces, quotes and dollar signs", func() {
		cfg := &CodeRepoConfig{CodeRepoBuildConfig: CodeRepoBuildConfig{DockerBuildArgs: map[string]string{
			"GREETING": "it's hello world",
			"PRICE":    "$5",
			"EMPTY":    "",
		}}}

		Expect(cfg.ValidateDockerBuildArgs()).To(Succeed())
	})

	DescribeTable("rejects args that break line-based passing",
		func(args map[string]string, msg string) {
			err := (&CodeRepoConfig{CodeRepoBuildConfig: CodeRepoBuildConfig{DockerBuildArgs: args}}).ValidateDockerBuildArgs()

			Expect(err).To(MatchError(ContainSubstring(msg)))
		},
		Entry("empty key", map[string]string{"": "1"}, `key ""`),
		Entry("key with equal sign", map[string]string{"A=B": "1"}, `key "A=B"`),
		Entry("key with newline", map[string]string{"A\nB": "1"}, `key "A\nB"`),
		// 值里独占一行的结束标记会提前闭合脚本中的 heredoc
		Entry(
			"value closing the heredoc",
			map[string]string{"A": "1\nBKMS_BUILD_ARGS_EOF\ntouch /tmp/pwned"},
			"value of A must not contain line breaks",
		),
		Entry("value with carriage return", map[string]string{"A": "1\r"}, "value of A must not contain line breaks"),
	)
})

var _ = Describe("ParseOptionalBuildConfigID", func() {
	It("returns nil when input is empty or whitespace", func() {
		id, err := ParseOptionalBuildConfigID("")
		Expect(err).NotTo(HaveOccurred())
		Expect(id).To(BeNil())

		id, err = ParseOptionalBuildConfigID("   ")
		Expect(err).NotTo(HaveOccurred())
		Expect(id).To(BeNil())
	})

	It("parses a valid non-zero ObjectID hex", func() {
		want := bson.NewObjectID()
		id, err := ParseOptionalBuildConfigID("  " + want.Hex() + "  ")
		Expect(err).NotTo(HaveOccurred())
		Expect(id).NotTo(BeNil())
		Expect(*id).To(Equal(want))
	})

	It("returns ErrInvalidBuildConfigID for invalid hex or zero ObjectID", func() {
		_, err := ParseOptionalBuildConfigID("not-an-object-id")
		Expect(err).To(MatchError(ErrInvalidBuildConfigID))

		_, err = ParseOptionalBuildConfigID(bson.NilObjectID.Hex())
		Expect(err).To(MatchError(ErrInvalidBuildConfigID))
	})
})
