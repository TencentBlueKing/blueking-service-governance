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

package serializer_test

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin/binding"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
)

const testOverflowCommandCount = imagebuild.MaxPlatformBuildCommandCount + 1

var _ = Describe("Build config serializers", func() {
	Describe("UpdateBuildSourceInput", func() {
		const id = "abcdef0123456789abcdef01"
		It("should allow omitted updates and multiple configs sharing one branch", func() {
			input := serializer.UpdateBuildSourceInput{CodeRepo: &serializer.CodeRepoInput{
				Type: "git", RepoURL: "https://git.example.com/demo/repo.git",
			}}
			Expect(binding.Validator.ValidateStruct(input)).To(Succeed())
			input.BranchUpdates = []serializer.BranchUpdateInput{
				{ConfigID: id, DefaultBranch: " main\t"},
				{ConfigID: "abcdef0123456789abcdef02", DefaultBranch: "main"},
			}
			Expect(binding.Validator.ValidateStruct(input)).To(Succeed())
			branches, err := input.BranchesByConfigID()
			Expect(err).NotTo(HaveOccurred())
			Expect(branches).To(HaveLen(2))
			for _, branch := range branches {
				Expect(branch).To(Equal("main"))
			}
		})

		It("should reject repeated IDs even with different casing and blank branches", func() {
			input := serializer.UpdateBuildSourceInput{BranchUpdates: []serializer.BranchUpdateInput{
				{ConfigID: id, DefaultBranch: "main"},
				{ConfigID: strings.ToUpper(id), DefaultBranch: "dev"},
			}}
			_, err := input.BranchesByConfigID()
			Expect(err).To(MatchError(serializer.ErrDuplicateBranchConfigID))
			input.BranchUpdates = []serializer.BranchUpdateInput{{ConfigID: id, DefaultBranch: " "}}
			_, err = input.BranchesByConfigID()
			Expect(err).To(MatchError(serializer.ErrBlankDefaultBranch))
		})

		It("should reject a zero config ID before querying the store", func() {
			input := serializer.UpdateBuildSourceInput{BranchUpdates: []serializer.BranchUpdateInput{
				{ConfigID: strings.Repeat("0", 24), DefaultBranch: "main"},
			}}
			_, err := input.BranchesByConfigID()
			Expect(err).To(MatchError(imagebuild.ErrInvalidBuildConfigID))
		})
	})

	DescribeTable(
		"AppURIInput validation",
		func(input serializer.AppURIInput, wantErr bool) {
			err := binding.Validator.ValidateStruct(input)
			if wantErr {
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed on the 'uri_slug' tag"))
				return
			}
			Expect(err).NotTo(HaveOccurred())
		},
		Entry("accepts URI slug app IDs", serializer.AppURIInput{AppID: "app_123-Test"}, false),
		Entry("rejects app IDs with slash", serializer.AppURIInput{AppID: "app/test"}, true),
	)

	It("maps platform build config from model", func() {
		output := new(serializer.BuildConfigOutputObj).FromModel(&imagebuild.AppBuildConfig{
			AppID:      "demo-app",
			SourceType: imagebuild.SourceTypeCodeRepository,
			CodeRepo: &imagebuild.CodeRepoConfig{
				CodeRepo: imagebuild.CodeRepo{
					Type:      imagebuild.RepositoryTypeTGit,
					RepoAlias: "demo",
					RepoURL:   "https://git.example.com/demo",
				},
				CodeRepoBuildConfig: imagebuild.CodeRepoBuildConfig{
					DefaultBranch:  "main",
					ImageBuildMode: imagebuild.ImageBuildModePlatform,
					PlatformBuildConfig: &imagebuild.PlatformBuildConfig{
						BuilderImage: "golang:1.24",
						RunnerImage:  "debian:12",
						ArtifactDir:  "/dist",
						Commands: &imagebuild.BuildCommands{
							PreBuild: []string{"go mod download"},
							Start:    "./app",
						},
						ExtraFiles: []string{"data/key.pem", "certs"},
					},
				},
			},
		})

		Expect(output.CodeRepo.ImageBuildMode).To(Equal("platform"))
		Expect(output.CodeRepo.PlatformBuildConfig).To(Equal(&serializer.PlatformBuildConfigOutputObj{
			BuilderImage: "golang:1.24",
			RunnerImage:  "debian:12",
			ArtifactDir:  "/dist",
			Commands: &serializer.BuildCommandsOutputObj{
				PreBuild:   []string{"go mod download"},
				Build:      []string{},
				RuntimeEnv: []string{},
				Start:      "./app",
			},
			ExtraFiles: []string{"data/key.pem", "certs"},
		}))
	})

	Describe("Platform build config validation", func() {
		platformRepoInput := func(mut func(*serializer.RepositoryBuildConfigInput)) *serializer.RepositoryBuildConfigInput {
			input := &serializer.RepositoryBuildConfigInput{
				Type:           string(imagebuild.RepositoryTypeTGit),
				DefaultBranch:  "main",
				RepoAlias:      "demo",
				RepoURL:        "https://git.example.com/demo",
				ImageBuildMode: string(imagebuild.ImageBuildModePlatform),
				PlatformBuildConfig: &serializer.PlatformBuildConfigInput{
					BuilderImage: "golang:1.24",
					RunnerImage:  "debian:12",
					Commands: &serializer.BuildCommandsInput{
						Build: []string{"go build -o app ./cmd/server"},
						Start: "./app",
					},
				},
			}
			if mut != nil {
				mut(input)
			}
			return input
		}

		It("rejects missing platform build config", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig = nil
			}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError("buildConfig.repoBuildConfig.platformBuildConfig is required"))
		})

		It("rejects repository dockerfile mode when platform build config is provided", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.ImageBuildMode = string(imagebuild.ImageBuildModeRepositoryDockerfile)
			}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(
				"buildConfig.repoBuildConfig.platformBuildConfig " +
					"must be empty when imageBuildMode is repositoryDockerfile",
			))
		})

		It("accepts missing platform build commands", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig.Commands = nil
			}).ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})

		It("accepts empty start command when build commands are empty", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig.Commands.Build = nil
				input.PlatformBuildConfig.Commands.Start = ""
			}).ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})

		It("accepts empty start command when build commands are set", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig.Commands.Start = ""
			}).ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})

		It("rejects command lists exceeding the max count", func() {
			commands := make([]string, testOverflowCommandCount)
			for i := range commands {
				commands[i] = "echo ok"
			}
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig.Commands.PreBuild = commands
			}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.commands.preBuild length must not exceed",
			)))
		})

		It("rejects commands containing only whitespace", func() {
			err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.PlatformBuildConfig.Commands.Start = strings.Repeat(" ", 3)
			}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(
				"buildConfig.repoBuildConfig.platformBuildConfig.commands.start must not be blank",
			))
		})

		DescribeTable("stores normalized artifact dir",
			func(artifactDir, expected string) {
				cfg, err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
					input.PlatformBuildConfig.ArtifactDir = artifactDir
				}).ToModel()

				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.PlatformBuildConfig.ArtifactDir).To(Equal(expected))
			},
			// 空串表示未配置，构建时由生成器按语言默认值 /out 生效
			Entry("empty keeps unset", "", ""),
			Entry("plain path", "/out/bin", "/out/bin"),
			Entry("trailing slash", "/out/bin/", "/out/bin"),
			Entry("duplicated slashes", "/out//bin", "/out/bin"),
			Entry("dot segment", "/out/./bin", "/out/bin"),
			Entry("dots inside segment", "/out/a..b", "/out/a..b"),
			Entry(
				"max length",
				"/"+strings.Repeat("a", imagebuild.MaxPlatformBuildArtifactDirLen-1),
				"/"+strings.Repeat("a", imagebuild.MaxPlatformBuildArtifactDirLen-1),
			),
		)

		DescribeTable(
			"rejects invalid artifact dir",
			func(artifactDir, rule string) {
				cfg, err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
					input.PlatformBuildConfig.ArtifactDir = artifactDir
				}).ToModel()

				Expect(cfg).To(BeNil())
				Expect(err).To(MatchError(ContainSubstring(
					"buildConfig.repoBuildConfig.platformBuildConfig.artifactDir",
				)))
				Expect(err).To(MatchError(ContainSubstring(rule)))
			},
			Entry("relative path", "out", "must be an absolute path"),
			Entry("root", "/", "must not be the root directory"),
			Entry("root after clean", "/./", "must not be the root directory"),
			Entry("parent segment", "/out/../etc", "must not contain '..' path segment"),
			Entry("space", "/out/my dir", "only letters, digits, dot, underscore, hyphen and slash are allowed"),
			Entry(
				"shell metacharacter",
				"/out;rm -rf /",
				"only letters, digits, dot, underscore, hyphen and slash are allowed",
			),
			Entry(
				"too long",
				"/"+strings.Repeat("a", imagebuild.MaxPlatformBuildArtifactDirLen),
				"length must not exceed 128",
			),
		)

		It("rejects docker build arg values containing line breaks", func() {
			cfg, err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.DockerBuildArgs = map[string]string{"A": "1\nBKMS_BUILD_ARGS_EOF"}
			}).ToModel()

			Expect(cfg).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("buildConfig.repoBuildConfig.dockerBuildArgs")))
			Expect(err).To(MatchError(ContainSubstring("value of A must not contain line breaks")))
		})

		It("keeps valid docker build args", func() {
			cfg, err := platformRepoInput(func(input *serializer.RepositoryBuildConfigInput) {
				input.DockerBuildArgs = map[string]string{"A": "it's 1"}
			}).ToModel()

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.DockerBuildArgs).To(Equal(map[string]string{"A": "it's 1"}))
		})
	})

	Describe("Platform build extra files validation", func() {
		platformRepoInput := func(extraFiles []string) *serializer.RepositoryBuildConfigInput {
			return &serializer.RepositoryBuildConfigInput{
				Type:           string(imagebuild.RepositoryTypeTGit),
				DefaultBranch:  "main",
				RepoAlias:      "demo",
				RepoURL:        "https://git.example.com/demo",
				ImageBuildMode: string(imagebuild.ImageBuildModePlatform),
				PlatformBuildConfig: &serializer.PlatformBuildConfigInput{
					BuilderImage: "golang:1.24",
					RunnerImage:  "debian:12",
					ExtraFiles:   extraFiles,
				},
			}
		}

		It("accepts a valid extra files list", func() {
			err := platformRepoInput([]string{
				"data/key.pem",
				"certs",
				"data/*.pem",
				"*.json",
			}).ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})

		It("accepts empty extra files", func() {
			err := platformRepoInput(nil).ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})

		It("rejects parent path segments", func() {
			err := platformRepoInput([]string{"data/key.pem", "foo/../bar"}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[1] must not contain '..'",
			)))
		})

		It("rejects absolute paths", func() {
			err := platformRepoInput([]string{"/etc/passwd"}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] must not start with '/'",
			)))
		})

		It("rejects duplicated paths after trim", func() {
			err := platformRepoInput([]string{"data/key.pem", "  data/key.pem  "}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[1] is duplicated",
			)))
		})

		It("rejects extra files exceeding the max count", func() {
			extraFiles := make([]string, imagebuild.MaxPlatformBuildExtraFileCount+1)
			for i := range extraFiles {
				extraFiles[i] = "file-" + strconv.Itoa(i)
			}
			err := platformRepoInput(extraFiles).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles length must not exceed",
			)))
		})

		It("rejects an extra file longer than the max length", func() {
			err := platformRepoInput([]string{strings.Repeat("a", imagebuild.MaxPlatformBuildExtraFileLen+1)}).
				ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] length must not exceed",
			)))
		})

		It("rejects extra files containing newline characters", func() {
			err := platformRepoInput([]string{"data/key.pem\ncerts"}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] must not contain newline characters",
			)))
		})

		It("rejects extra files containing whitespace", func() {
			err := platformRepoInput([]string{"my key.pem"}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] " +
					"must not contain whitespace or Dockerfile-unsafe characters",
			)))
		})

		It("rejects extra files that look like COPY options", func() {
			err := platformRepoInput([]string{"--from=builder"}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] must not start with '-'",
			)))
		})

		It("rejects copying the entire build context", func() {
			err := platformRepoInput([]string{"."}).ValidatePlatformBuildConfig()

			Expect(err).To(MatchError(ContainSubstring(
				"buildConfig.repoBuildConfig.platformBuildConfig.extraFiles[0] must not copy the entire build context",
			)))
		})

		It("accepts extra files whose rune count is within the max length", func() {
			err := platformRepoInput([]string{strings.Repeat("文", imagebuild.MaxPlatformBuildExtraFileLen)}).
				ValidatePlatformBuildConfig()

			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("reuses stored image credentials only for the same registry and username", func() {
		previous := &imagebuild.ImageConfig{
			Name:     "registry.example.com:5000/previous",
			Username: "kept-user",
			Password: "kept-pass",
		}
		input := &serializer.ImageBuildConfigInput{Name: "registry.example.com:5000/demo"}

		image, err := input.ToModel(previous)
		Expect(err).NotTo(HaveOccurred())
		Expect(image).To(Equal(&imagebuild.ImageConfig{
			Name:     input.Name,
			Username: previous.Username,
			Password: previous.Password,
		}))

		user := "other"
		input.Username = &user
		_, err = input.ToModel(previous)
		Expect(err).To(HaveOccurred())

		input.Username = nil
		input.Name = "registry.example.com:5001/demo"
		_, err = input.ToModel(previous)
		Expect(err).To(HaveOccurred())

		input.UseWorkspaceCredential = true
		image, err = input.ToModel(previous)
		Expect(err).NotTo(HaveOccurred())
		Expect(image).To(Equal(&imagebuild.ImageConfig{Name: input.Name, UseWorkspaceCredential: true}))
	})

	It("accepts mixed-case image repository paths and keeps the original name", func() {
		input := &serializer.ImageBuildConfigInput{Name: "registry.example.com:5000/Team/App"}

		image, err := input.ToModel(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(image).To(Equal(&imagebuild.ImageConfig{Name: input.Name}))

		previous := &imagebuild.ImageConfig{
			Name:     "registry.example.com:5000/Team/Previous",
			Username: "kept-user",
			Password: "kept-pass",
		}
		image, err = input.ToModel(previous)
		Expect(err).NotTo(HaveOccurred())
		Expect(image).To(Equal(&imagebuild.ImageConfig{
			Name:     input.Name,
			Username: previous.Username,
			Password: previous.Password,
		}))
	})
})
