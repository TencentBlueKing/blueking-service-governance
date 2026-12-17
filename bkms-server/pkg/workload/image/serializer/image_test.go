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
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin/binding"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelinevar"
	imgbuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	deploytypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

var _ = Describe("Image serializers", func() {
	DescribeTable(
		"AppImageTagURIInput validation",
		func(input serializer.AppImageTagURIInput, expectedErrSubstrings []string) {
			err := binding.Validator.ValidateStruct(input)
			if len(expectedErrSubstrings) == 0 {
				Expect(err).NotTo(HaveOccurred())
				return
			}

			Expect(err).To(HaveOccurred())
			for _, expected := range expectedErrSubstrings {
				Expect(err.Error()).To(ContainSubstring(expected))
			}
		},
		Entry("valid app and tag path", serializer.AppImageTagURIInput{
			AppID: "app-valid-1",
			Tag:   "v1.0.0",
		}, nil),
		Entry("missing tag", serializer.AppImageTagURIInput{
			AppID: "app-valid-1",
		}, []string{
			"AppImageTagURIInput.Tag",
			"failed on the 'required' tag",
		}),
		Entry("tag too long", serializer.AppImageTagURIInput{
			AppID: "app-valid-1",
			Tag:   strings.Repeat("a", 129),
		}, []string{
			"AppImageTagURIInput.Tag",
			"failed on the 'max' tag",
		}),
		Entry("invalid app id", serializer.AppImageTagURIInput{
			AppID: "app/test",
			Tag:   "v1.0.0",
		}, []string{
			"AppImageTagURIInput.AppID",
			"failed on the 'uri_slug' tag",
		}),
	)

	It("marshals image count and size as strings", func() {
		builtAt := time.Date(2026, 5, 27, 15, 0, 0, 0, time.UTC)
		payload := serializer.ListAppImagesOutput{
			Data: &serializer.PaginatedAppImagesOutputObjs{
				Count: 1,
				Results: []*serializer.AppImageOutputObj{
					{
						Repository: "repo/test",
						Tag:        "v1.0.0",
						Size:       1024,
						BuiltAt:    &builtAt,
					},
				},
				SnapshotStatus: &serializer.SnapshotStatusInfoOutputObj{
					RefreshStatus: string(snapshot.RefreshStatusIdle),
				},
			},
		}

		body, err := json.Marshal(payload)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(body)).To(ContainSubstring(`"count":"1"`))
		Expect(string(body)).To(ContainSubstring(`"size":"1024"`))
	})

	It("fills app image build config metadata from the snapshot", func() {
		buildConfigID := bson.NewObjectID()

		output := new(serializer.AppImageOutputObj).FromModel(
			snapshot.Image{Tag: "v1", BuildConfigID: &buildConfigID},
			"repo/test",
			nil,
			nil,
			nil,
			nil,
			"triton",
		)
		Expect(output.BuildConfigID).To(Equal(buildConfigID.Hex()))
		Expect(output.BuildConfigName).To(Equal("triton"))
	})

	It("fills deployable image tag build config metadata from the snapshot", func() {
		buildConfigID := bson.NewObjectID()

		output := new(serializer.DeployableImageTagOutputObj).FromModel(
			snapshot.Image{Tag: "v1", BuildConfigID: &buildConfigID},
			"triton",
		)
		Expect(output.BuildConfigID).To(Equal(buildConfigID.Hex()))
		Expect(output.BuildConfigName).To(Equal("triton"))
	})

	Describe("NewImageSourceMaterial", func() {
		newRecord := func(checkoutBy, revision string) *imgbuild.Record {
			return &imgbuild.Record{
				Params: map[string]string{
					pipelineparam.RepoURL:        "https://git.example.com/team/platform.git",
					pipelineparam.RepoCheckoutBy: checkoutBy,
					pipelineparam.RepoRevision:   revision,
				},
				Extras: map[string]string{
					pipelinevar.GitRepoURL:          "https://git.example.com/team/demo.git",
					pipelinevar.GitRepoHeadCommitID: "5c9e0b41d2a64f0e9c8b7a6d5e4f3a2b1c0d9e8f",
				},
			}
		}

		It("returns nil without build record", func() {
			Expect(serializer.NewImageSourceMaterial(nil)).To(BeNil())
		})

		It("builds branch source material from the checked out repository", func() {
			material := serializer.NewImageSourceMaterial(newRecord("BRANCH", "main"))
			Expect(material).To(Equal(&serializer.ImageSourceMaterialOutputObj{
				RevisionType: "branch",
				Revision:     "main",
				CommitID:     "5c9e0b41d2a64f0e9c8b7a6d5e4f3a2b1c0d9e8f",
				RepoURL:      "https://git.example.com/team/demo.git",
				CommitURL:    "https://git.example.com/team/demo/commit/5c9e0b41d2a64f0e9c8b7a6d5e4f3a2b1c0d9e8f",
			}))
		})

		It("keeps revision type of tag and commit builds", func() {
			tagBuild := serializer.NewImageSourceMaterial(newRecord("TAG", "v1.9.0"))
			Expect(tagBuild.RevisionType).To(Equal("tag"))
			commitBuild := serializer.NewImageSourceMaterial(newRecord("COMMIT_ID", "a1b2c3d4"))
			Expect(commitBuild.RevisionType).To(Equal("commit"))
		})

		It("falls back to the platform repository when pipeline repo url is missing", func() {
			record := newRecord("BRANCH", "main")
			delete(record.Extras, pipelinevar.GitRepoURL)
			material := serializer.NewImageSourceMaterial(record)
			Expect(material.RepoURL).To(Equal("https://git.example.com/team/platform.git"))
			Expect(material.CommitURL).To(HavePrefix("https://git.example.com/team/platform/commit/"))
		})

		It("returns nil when commit id is missing", func() {
			record := newRecord("BRANCH", "main")
			record.Extras[pipelinevar.GitRepoHeadCommitID] = ""
			Expect(serializer.NewImageSourceMaterial(record)).To(BeNil())
		})

		It("leaves commit url empty for non-http repository", func() {
			record := newRecord("BRANCH", "main")
			record.Extras[pipelinevar.GitRepoURL] = "git@git.example.com:team/demo.git"
			Expect(serializer.NewImageSourceMaterial(record).CommitURL).To(BeEmpty())
		})

		It("marshals null source material for images without build record", func() {
			body, err := json.Marshal(new(serializer.AppImageOutputObj).FromModel(
				snapshot.Image{Tag: "synced"}, "repo/test", nil, nil, nil, nil, "",
			))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(body)).To(ContainSubstring(`"sourceMaterial":null`))
		})
	})

	It("fills deployed envs with display name, type and kind, skipping unknown envs", func() {
		envMap := map[string]envmodel.Environment{
			"dev": {Name: "dev", DisplayName: "开发", Type: "development", Kind: envmodel.EnvironmentKindStandard},
			"feat-demo": {
				Name: "feat-demo", DisplayName: "需求联调", Type: "development", Kind: envmodel.EnvironmentKindFeature,
			},
		}
		deployed := []deploytypes.ImageTagEnvPair{
			{ImageTag: "v1", EnvName: "dev"},
			{ImageTag: "v1", EnvName: "feat-demo"},
			// 已删除的环境不在映射中，不返回
			{ImageTag: "v1", EnvName: "deleted-env"},
		}

		output := new(serializer.AppImageOutputObj).FromModel(
			snapshot.Image{Tag: "v1"}, "repo/test", nil, deployed, envMap, nil, "",
		)
		Expect(output.DeployedEnvs).To(Equal([]*serializer.DeployedEnvInfoOutputObj{
			{EnvName: "dev", EnvDisplayName: "开发", EnvType: "development", EnvKind: "standard"},
			{EnvName: "feat-demo", EnvDisplayName: "需求联调", EnvType: "development", EnvKind: "feature"},
		}))
	})

	It("lists sorted production env names including production feature envs", func() {
		envMap := map[string]envmodel.Environment{
			"prod":      {Name: "prod", Type: "production", Kind: envmodel.EnvironmentKindStandard},
			"feat-prod": {Name: "feat-prod", Type: "production", Kind: envmodel.EnvironmentKindFeature},
			"dev":       {Name: "dev", Type: "development", Kind: envmodel.EnvironmentKindStandard},
			"feat-dev":  {Name: "feat-dev", Type: "development", Kind: envmodel.EnvironmentKindFeature},
			"a-prod":    {Name: "a-prod", Type: "production", Kind: envmodel.EnvironmentKindStandard},
		}
		Expect(serializer.ProductionEnvNames(envMap)).To(Equal([]string{"a-prod", "feat-prod", "prod"}))
		Expect(serializer.ProductionEnvNames(nil)).To(BeEmpty())
	})

	It("marshals refresh counters as strings", func() {
		payload := serializer.RefreshAppImagesOutput{
			Data: &serializer.RefreshResultInfoOutputObj{
				Status:        "success",
				Message:       "done",
				AddedTagCnt:   2,
				RemovedTagCnt: 1,
			},
		}

		body, err := json.Marshal(payload)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(body)).To(ContainSubstring(`"addedTagCnt":"2"`))
		Expect(string(body)).To(ContainSubstring(`"removedTagCnt":"1"`))
	})

	It("returns idle snapshot status when model is nil", func() {
		output := new(serializer.SnapshotStatusInfoOutputObj).FromModel(nil)
		Expect(output.RefreshStatus).To(Equal(string(snapshot.RefreshStatusIdle)))
	})

	It("validates deployable image tag pagination input", func() {
		input := serializer.ListDeployableImageTagsQueryInput{
			Keyword:       "v1",
			BuildConfigID: bson.NewObjectID().Hex(),
			Unassociated:  true,
			Page:          1,
			PageSize:      20,
		}

		err := binding.Validator.ValidateStruct(input)
		Expect(err).NotTo(HaveOccurred())
	})

	It("validates app image list build config filters", func() {
		input := serializer.ListAppImagesQueryInput{
			Keyword:       "v1",
			BuildConfigID: bson.NewObjectID().Hex(),
			Unassociated:  true,
			Page:          1,
			PageSize:      20,
		}

		err := binding.Validator.ValidateStruct(input)
		Expect(err).NotTo(HaveOccurred())
	})

	It("rejects combining buildConfigID with unassociated", func() {
		err := serializer.ValidateBuildConfigFilter(bson.NewObjectID().Hex(), true)
		Expect(err).To(HaveOccurred())
	})

	It("allows filtering only by buildConfigID or only by unassociated", func() {
		Expect(serializer.ValidateBuildConfigFilter(bson.NewObjectID().Hex(), false)).To(Succeed())
		Expect(serializer.ValidateBuildConfigFilter("", true)).To(Succeed())
	})

	It("rejects invalid deployable image tag page size", func() {
		input := serializer.ListDeployableImageTagsQueryInput{
			Page:     1,
			PageSize: 7,
		}

		err := binding.Validator.ValidateStruct(input)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("ListDeployableImageTagsQueryInput.PageSize"))
		Expect(err.Error()).To(ContainSubstring(strings.TrimSpace("failed on the 'oneof' tag")))
	})

	DescribeTable(
		"ListCustomRuntimeImageTagsQueryInput name validation",
		func(name string, expectValid bool) {
			input := serializer.ListCustomRuntimeImageTagsQueryInput{
				Name:     name,
				Page:     1,
				PageSize: 10,
			}
			err := binding.Validator.ValidateStruct(input)
			if expectValid {
				Expect(err).NotTo(HaveOccurred())
				return
			}
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("ListCustomRuntimeImageTagsQueryInput.Name"))
			Expect(err.Error()).To(ContainSubstring("failed on the 'custom_image_repo' tag"))
		},
		Entry("accepts registry host and path", "docker.bkrepo.example.com/demo/repo/my-golang", true),
		Entry("rejects short docker hub name", "nginx", false),
		Entry("rejects name without registry host", "library/nginx", false),
		Entry("rejects tagged name", "registry.example.com/team/runtime:latest", false),
	)

	DescribeTable(
		"RefreshCustomRuntimeImageTagsInput name validation",
		func(name string, expectValid bool) {
			input := serializer.RefreshCustomRuntimeImageTagsInput{Name: name}
			err := binding.Validator.ValidateStruct(input)
			if expectValid {
				Expect(err).NotTo(HaveOccurred())
				return
			}
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("RefreshCustomRuntimeImageTagsInput.Name"))
			Expect(err.Error()).To(ContainSubstring("failed on the 'custom_image_repo' tag"))
		},
		Entry("accepts registry host and path", "registry.example.com:5000/team/runtime/base", true),
		Entry("rejects short docker hub name", "nginx", false),
	)
})
