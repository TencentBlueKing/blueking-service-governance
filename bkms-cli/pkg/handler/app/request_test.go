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

// Package app 提供应用创建相关的处理逻辑
package app

import (
	"encoding/json"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

var _ = Describe("buildCreateAppRequest", func() {
	Describe("buildAppID", func() {
		It("should concatenate name and suffix when total length is within limit", func() {
			id, err := buildAppID("my-app", "-abc123")
			Expect(err).NotTo(HaveOccurred())
			Expect(id).To(Equal("my-app-abc123"))
		})

		It("should return error when name + suffix exceeds maxIDLength", func() {
			longName := strings.Repeat("a", 60)
			_, err := buildAppID(longName, "-abcdef")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("exceeds"))
		})
	})

	// ==================== 平台托管应用请求组装（trpc 新写法） ====================
	Describe("appmodel trpc type", func() {
		newSpec := func() *AppCreateSpec {
			return &AppCreateSpec{
				Name:      "my-trpc-app",
				Framework: "trpc",
				Language:  "go",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "mirrors.tencent.com/myns/my-trpc-app",
					},
				},
				AppModelSpec: &AppModelSpecSpec{
					Command: []string{"/app/bin/server"},
					Args:    []string{"--config", "/app/conf/trpc_go.yaml"},
					EnvVars: []VariableSpec{
						{Key: "ENV", Value: "prod", Description: "环境"},
					},
				},
				FrameworkConfigFile: &FrameworkConfigFileSpec{
					Name:     "trpc_go.yaml",
					MountDir: "/app/conf",
				},
			}
		}

		It("should build the bkmsApp request", func() {
			spec := newSpec()
			Expect(spec.Validate()).To(Succeed())

			legacy, req, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(legacy).To(BeNil())

			Expect(req.ID).To(Equal("test-app-id"))
			Expect(req.Name).To(Equal("my-trpc-app"))
			Expect(req.Framework).To(Equal("trpc"))
			Expect(req.Language).To(Equal("go"))

			// buildConfig 直接透传
			Expect(req.BuildConfig).To(Equal(spec.BuildConfig))

			// 启动配置平铺，不再包含框架 spec
			Expect(req.AppModelSpec.Command).To(Equal([]string{"/app/bin/server"}))
			Expect(req.AppModelSpec.EnvVars).To(HaveLen(1))
			Expect(req.AppModelSpec.EnvVars[0].Key).To(Equal("ENV"))

			// 框架配置文件
			Expect(
				req.FrameworkConfigFile,
			).To(Equal(&FrameworkConfigFileSpec{Name: "trpc_go.yaml", MountDir: "/app/conf"}))
		})

		It("should build the taf request", func() {
			spec := &AppCreateSpec{
				Name:      "my-taf-app",
				Framework: "taf",
				Language:  "cpp",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "mirrors.tencent.com/myns/my-taf-app",
					},
				},
				AppModelSpec: &AppModelSpecSpec{},
				FrameworkConfigFile: &FrameworkConfigFileSpec{
					Name:     "config.conf",
					MountDir: "/usr/local/taf/conf",
				},
			}
			Expect(spec.Validate()).To(Succeed())

			_, req, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Framework).To(Equal("taf"))
			Expect(req.Language).To(Equal("cpp"))
			Expect(req.FrameworkConfigFile.Name).To(Equal("config.conf"))
			Expect(req.FrameworkConfigFile.Content).To(BeEmpty())
		})

		It("should build the blank request without frameworkConfigFile", func() {
			spec := &AppCreateSpec{
				Name:      "my-blank-app",
				Framework: "blank",
				Language:  "python",
				BuildConfig: &BuildConfigSpec{
					SourceType:       "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{Name: "img"},
				},
				AppModelSpec: &AppModelSpecSpec{
					Command: []string{"python3", "app.py"},
				},
			}
			Expect(spec.Validate()).To(Succeed())

			_, req, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Framework).To(Equal("blank"))
			Expect(req.Language).To(Equal("python"))
			Expect(req.FrameworkConfigFile).To(BeNil())
		})
	})

	// ==================== helm 类型请求组装 ====================
	Describe("helm type", func() {
		It("should fill default valueFiles when not specified", func() {
			spec := &AppCreateSpec{
				Name: "my-helm-app",
				Type: "helm",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "mirrors.tencent.com/myns/my-helm-app",
					},
				},
				HelmSpec: &HelmSpecSpec{
					HelmSource: &HelmSourceSpec{
						RepoType: "HelmRepo",
						HelmRepoConfig: &HelmRepoConfigSpec{
							RepoURL:   "https://charts.example.com",
							ChartName: "my-chart",
						},
					},
				},
			}

			req, bkms, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(bkms).To(BeNil())

			Expect(req.HelmSpec.HelmSource.ValueFiles).To(Equal([]string{"values.yaml"}))
			Expect(req.HelmSpec.HelmSource.RepoType).To(Equal("HelmRepo"))
			Expect(req.HelmSpec.HelmSource.HelmRepoConfig.ChartName).To(Equal("my-chart"))
		})

		It("should use user-specified valueFiles", func() {
			spec := &AppCreateSpec{
				Name: "my-helm-app",
				Type: "helm",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "mirrors.tencent.com/myns/my-helm-app",
					},
				},
				HelmSpec: &HelmSpecSpec{
					HelmSource: &HelmSourceSpec{
						RepoType:   "GitRepo",
						ValueFiles: []string{"values.yaml", "values-prod.yaml"},
						GitRepoConfig: &GitRepoConfigSpec{
							Type:      "TGit",
							RepoAlias: "myrepo",
							RepoURL:   "https://git.example.com/charts.git",
							Revision:  "main",
							SourceDir: "./charts/my-chart",
						},
					},
				},
			}

			req, bkms, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(bkms).To(BeNil())

			Expect(req.HelmSpec.HelmSource.ValueFiles).To(Equal([]string{"values.yaml", "values-prod.yaml"}))
			Expect(req.HelmSpec.HelmSource.GitRepoConfig.Type).To(Equal("TGit"))
			Expect(req.HelmSpec.HelmSource.GitRepoConfig.RepoAlias).To(Equal("myrepo"))
		})

		It("should support agones type", func() {
			spec := &AppCreateSpec{
				Name: "my-agones-app",
				Type: "agones",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "mirrors.tencent.com/myns/my-agones-app",
					},
				},
				HelmSpec: &HelmSpecSpec{
					HelmSource: &HelmSourceSpec{
						RepoType: "BCSRepo",
						BCSRepoConfig: &BCSRepoConfigSpec{
							ProjectCode: "my-project",
							RepoName:    "my-repo",
							ChartName:   "my-chart",
						},
					},
				},
			}

			req, _, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())
			Expect(req.Type).To(Equal("agones"))
			Expect(req.HelmSpec.HelmSource.BCSRepoConfig.ProjectCode).To(Equal("my-project"))
		})
	})

	// ==================== 构建方式透传 ====================
	Describe("build config passthrough", func() {
		It("should pass through codeRepository build config", func() {
			spec := &AppCreateSpec{
				Name:      "my-repo-app",
				Framework: "trpc",
				Language:  "go",
				BuildConfig: &BuildConfigSpec{
					SourceType: "codeRepository",
					RepoBuildConfig: &RepoBuildConfigSpec{
						Type:            "TGit",
						RepoAlias:       "myrepo",
						RepoURL:         "https://git.example.com/myrepo.git",
						DefaultBranch:   "main",
						SourceDir:       "./src",
						Dockerfile:      "Dockerfile.prod",
						DockerBuildArgs: map[string]string{"GO_VERSION": "1.21"},
					},
				},
				AppModelSpec:        &AppModelSpecSpec{},
				FrameworkConfigFile: &FrameworkConfigFileSpec{Name: "trpc_go.yaml", MountDir: "/app/conf"},
			}
			Expect(spec.Validate()).To(Succeed())

			_, req, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())

			Expect(req.BuildConfig.SourceType).To(Equal("codeRepository"))
			Expect(req.BuildConfig.RepoBuildConfig.Type).To(Equal("TGit"))
			Expect(req.BuildConfig.RepoBuildConfig.RepoAlias).To(Equal("myrepo"))
			Expect(req.BuildConfig.RepoBuildConfig.DockerBuildArgs).To(Equal(map[string]string{"GO_VERSION": "1.21"}))
		})

		It("should pass through pipeline build config", func() {
			spec := &AppCreateSpec{
				Name:      "my-pipe-app",
				Framework: "trpc",
				Language:  "go",
				BuildConfig: &BuildConfigSpec{
					SourceType: "pipeline",
					PipelineBuildConfig: &PipelineBuildConfigSpec{
						PipelineID: "p-xxxx",
						Params:     map[string]string{"env": "prod"},
					},
				},
				AppModelSpec:        &AppModelSpecSpec{},
				FrameworkConfigFile: &FrameworkConfigFileSpec{Name: "trpc_go.yaml", MountDir: "/app/conf"},
			}
			Expect(spec.Validate()).To(Succeed())

			_, req, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).NotTo(HaveOccurred())

			Expect(req.BuildConfig.SourceType).To(Equal("pipeline"))
			Expect(req.BuildConfig.PipelineBuildConfig.PipelineID).To(Equal("p-xxxx"))
			Expect(req.BuildConfig.PipelineBuildConfig.Params).To(Equal(map[string]string{"env": "prod"}))
		})
	})

	// ==================== YAML 字段完整透传到请求体 ====================
	// 回归：YAML 解析会静默忽略结构体未声明的字段，曾导致 artifactDir / extraFiles /
	// username / password / isSensitive 未提交到服务端。
	Describe("yaml fields reach the request body", func() {
		It("should send platform build, repo credential and sensitive env var fields on create", func() {
			content := `
name: my-platform-app
framework: trpc
language: go
buildConfig:
  sourceType: codeRepository
  repoBuildConfig:
    type: TGit
    repoAlias: myrepo
    repoURL: https://git.example.com/myrepo.git
    defaultBranch: main
    username: repo-user
    password: repo-pass
    imageBuildMode: platform
    platformBuildConfig:
      builderImage: golang:1.21
      runnerImage: alpine:3.18
      artifactDir: /out
      extraFiles: ["conf", "static"]
appModelSpec:
  envVars:
    - key: SECRET
      value: s3cr3t
      isSensitive: true
frameworkConfigFile:
  name: trpc_go.yaml
  mountDir: /app/conf
`
			var spec AppCreateSpec
			Expect(yaml.Unmarshal([]byte(content), &spec)).To(Succeed())
			Expect(spec.Validate()).To(Succeed())

			_, req, err := buildCreateAppRequest("test-app-id", &spec)
			Expect(err).NotTo(HaveOccurred())
			body, err := json.Marshal(req)
			Expect(err).NotTo(HaveOccurred())

			Expect(string(body)).To(ContainSubstring(`"username":"repo-user"`))
			Expect(string(body)).To(ContainSubstring(`"password":"repo-pass"`))
			Expect(string(body)).To(ContainSubstring(`"artifactDir":"/out"`))
			Expect(string(body)).To(ContainSubstring(`"extraFiles":["conf","static"]`))
			Expect(string(body)).To(ContainSubstring(`"isSensitive":true`))
		})

		It("should send platform build and repo credential fields on build-config update", func() {
			content := `
sourceType: codeRepository
codeRepo:
  type: TGit
  repoAlias: myrepo
  repoURL: https://git.example.com/myrepo.git
  defaultBranch: main
  username: repo-user
  password: repo-pass
  imageBuildMode: platform
  platformBuildConfig:
    builderImage: golang:1.21
    runnerImage: alpine:3.18
    artifactDir: /out
    extraFiles: ["conf"]
`
			var body client.AppBuildConfigUpdateBody
			Expect(yaml.Unmarshal([]byte(content), &body)).To(Succeed())
			payload, err := json.Marshal(body)
			Expect(err).NotTo(HaveOccurred())

			Expect(string(payload)).To(ContainSubstring(`"username":"repo-user"`))
			Expect(string(payload)).To(ContainSubstring(`"password":"repo-pass"`))
			Expect(string(payload)).To(ContainSubstring(`"artifactDir":"/out"`))
			Expect(string(payload)).To(ContainSubstring(`"extraFiles":["conf"]`))
		})
	})

	// ==================== 未知类型错误处理 ====================
	Describe("unknown type handling", func() {
		It("should return error for unsupported app type", func() {
			spec := &AppCreateSpec{
				Name: "my-app",
				Type: "unknown",
				BuildConfig: &BuildConfigSpec{
					SourceType: "imageRegistry",
					ImageBuildConfig: &ImageBuildConfigSpec{
						Name: "img",
					},
				},
			}
			_, _, err := buildCreateAppRequest("test-app-id", spec)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unsupported app type"))
		})
	})
})

var _ = Describe("rejectRemovedFields", func() {
	DescribeTable("rejects spec files written in the removed format",
		func(spec, expectedErr string) {
			err := rejectRemovedFields([]byte(spec))
			if expectedErr == "" {
				Expect(err).NotTo(HaveOccurred())
				return
			}
			Expect(err).To(MatchError(ContainSubstring(expectedErr)))
		},
		Entry("type: trpc", "name: a\ntype: trpc\n", "'type: trpc' is no longer supported"),
		Entry("type: taf", "name: a\ntype: taf\n", "'type: taf' is no longer supported"),
		Entry("type: bkmsApp", "name: a\ntype: bkmsApp\n", "should not be set"),
		Entry("appModelSpec.trpcSpec",
			"name: a\nframework: trpc\nappModelSpec:\n  trpcSpec:\n    language: go\n",
			"are no longer supported"),
		Entry("appModelSpec.tafSpec",
			"name: a\nframework: taf\nappModelSpec:\n  tafSpec:\n    fileName: config.conf\n",
			"are no longer supported"),
		Entry("new format passes", "name: a\nframework: blank\nlanguage: go\n", ""),
		Entry("helm passes", "name: a\ntype: helm\n", ""),
		// YAML 语法错误交给后续的结构体解析统一报错
		Entry("malformed yaml is deferred", "name: [a\n", ""),
	)
})
