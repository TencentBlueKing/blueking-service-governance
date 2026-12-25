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

package appcfg

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Local Editor", func() {
	var ctx context.Context
	var files *AppConfigFileStore
	var defStore *AppConfigFileDefStore
	var db *mongo.Database

	var appID string
	var normalAcf, overlayAcf *AppConfigFile

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()

		var err error
		files = testutil.NewStore(GinkgoT(), AppConfigFileMeta)
		db = testutil.NewDB(GinkgoT())
		defStore = testutil.NewStore(GinkgoT(), AppConfigFileDefMeta)

		appID = "test-app-" + stringx.Random(6)
		def := &AppConfigFileDef{
			AppID:      appID,
			Name:       "values.yaml",
			ConfigKind: ConfigKindFramework,
			Creator:    "tester",
		}
		err = defStore.Create(ctx, def)
		defID := def.ID
		Expect(err).NotTo(HaveOccurred())

		normalAcf = &AppConfigFile{
			DefID: defID,
			AppID: appID,
			Type:  AppConfigFileTypeNormal,
			VersionedContent: VersionedContent{
				ContentSourceType: ContentSourceTypeLocal,
			},
		}
		overlayAcf = &AppConfigFile{
			DefID:   defID,
			AppID:   appID,
			EnvName: "prod",
			Type:    AppConfigFileTypeOverlay,
			VersionedContent: VersionedContent{
				ContentSourceType: ContentSourceTypeLocal,
			},
		}
		err = files.Create(ctx, normalAcf)
		Expect(err).NotTo(HaveOccurred())
		err = files.Create(ctx, overlayAcf)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("GetEditableContentField", func() {
		It("should return Content for normal file", func() {
			field := newLocalAppConfigFileEditor(nil, normalAcf).GetEditableContentField()
			Expect(field).To(Equal(EditableContentFieldContent))
		})
		It("should return OverlayContent for overlay file", func() {
			field := newLocalAppConfigFileEditor(nil, overlayAcf).GetEditableContentField()
			Expect(field).To(Equal(EditableContentFieldOverlayContent))
		})
	})

	Context("SetContent", func() {
		It("should success for normal file", func() {
			err := newLocalAppConfigFileEditor(nil, normalAcf).SetContent("test: content")
			Expect(err).ToNot(HaveOccurred())
			Expect(normalAcf.Content).To(Equal(lo.ToPtr("test: content")))
		})
		It("should fail for overlay file", func() {
			err := newLocalAppConfigFileEditor(nil, overlayAcf).SetContent("test: content")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("only normal app config file can set"))
		})
	})

	Context("SetOverlayContent", func() {
		It("should fail for normal file", func() {
			err := newLocalAppConfigFileEditor(nil, normalAcf).SetOverlayContent("test: content")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("only overlay app config file can set"))
		})
		It("should success for overlay file", func() {
			err := newLocalAppConfigFileEditor(nil, overlayAcf).SetOverlayContent("overlay: true")
			Expect(err).ToNot(HaveOccurred())
			Expect(overlayAcf.OverlayContent).To(Equal(lo.ToPtr("overlay: true")))
		})
	})

	setUpAppConfigFixture := func() (base, overlay AppConfigFile) {
		def := &AppConfigFileDef{
			AppID:      appID,
			Name:       "fixture-values.yaml",
			ConfigKind: ConfigKindFramework,
			Creator:    "tester",
		}
		err := defStore.Create(ctx, def)
		defID := def.ID
		Expect(err).NotTo(HaveOccurred())

		baseContent := `global:
  image: myapp:latest
  replicas: 3`
		baseAcf := AppConfigFile{
			DefID: defID,
			AppID: appID,
			Type:  AppConfigFileTypeNormal,
			VersionedContent: VersionedContent{
				ContentSourceType: ContentSourceTypeLocal,
				Content:           &baseContent,
			},
		}
		err = files.Create(ctx, &baseAcf)
		Expect(err).NotTo(HaveOccurred())
		oid := baseAcf.ID

		overlayContent := `overlayVersion: "2"
patches:
- global:
    image: myapp:v2.0`
		overlayAcfNew := AppConfigFile{
			DefID:   defID,
			AppID:   appID,
			EnvName: "prod",
			Type:    AppConfigFileTypeOverlay,
			VersionedContent: VersionedContent{
				ContentSourceType:   ContentSourceTypeLocal,
				BaseAppConfigFileID: &oid,
				OverlayContent:      &overlayContent,
			},
		}
		err = files.Create(ctx, &overlayAcfNew)
		Expect(err).NotTo(HaveOccurred())

		return baseAcf, overlayAcfNew
	}

	Context("GetCompiledContent", func() {
		It("overlay type with base should work", func() {
			_, overlayAcfNew := setUpAppConfigFixture()

			result, err := newLocalAppConfigFileEditor(db, &overlayAcfNew).GetCompiledContent(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Compare the result with the expected merged content
			expectedYAML := `global:
  image: myapp:v2.0
  replicas: 3`

			equal, err := testutil.YAMLEqual(result, expectedYAML)
			Expect(err).ToNot(HaveOccurred())
			Expect(equal).To(BeTrue())
		})

		It("should return Content when OverlayContent is nil", func() {
			content := `global:
  image: myapp:latest
  replicas: 3`

			normalAcf.Content = &content
			normalAcf.OverlayContent = nil

			result, err := newLocalAppConfigFileEditor(nil, normalAcf).GetCompiledContent(ctx)
			Expect(err).ToNot(HaveOccurred())
			Expect(result).To(Equal(content))
		})

		It("should merge YAML content correctly", func() {
			baseContent := `global:
  image: myapp:latest
  replicas: 3
  env: development
database:
  host: db.example.com
  port: 5432
  ssl: false`

			overlayContent := `overlayVersion: "2"
patches:
- global:
   image: myapp:v2.0
   env: production
  database:
    ssl: true
  cache:
    enabled: true`

			normalAcf.Content = &baseContent
			overlayAcf.OverlayContent = &overlayContent
			overlayAcf.BaseAppConfigFileID = &normalAcf.ID
			_ = files.Replace(ctx, normalAcf, store.ByID(normalAcf.ID))
			_ = files.Replace(ctx, overlayAcf, store.ByID(overlayAcf.ID))

			result, err := newLocalAppConfigFileEditor(db, overlayAcf).GetCompiledContent(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Compare the result with the expected merged content
			expectedYAML := `global:
  image: myapp:v2.0
  replicas: 3
  env: production
database:
  host: db.example.com
  port: 5432
  ssl: true
cache:
  enabled: true`

			equal, err := testutil.YAMLEqual(result, expectedYAML)
			Expect(err).ToNot(HaveOccurred())
			Expect(equal).To(BeTrue())
		})

		It("should handle multiple patches correctly", func() {
			baseContent := `global:
  image: myapp:latest
  replicas: 3
  env: development`

			overlayContent := `overlayVersion: "2"
patches:
- global:
    image: myapp:v2.0
- global:
    env: production
- global:
    replicas: null`

			normalAcf.Content = &baseContent
			overlayAcf.OverlayContent = &overlayContent
			overlayAcf.BaseAppConfigFileID = &normalAcf.ID
			_ = files.Replace(ctx, normalAcf, store.ByID(normalAcf.ID))
			_ = files.Replace(ctx, overlayAcf, store.ByID(overlayAcf.ID))

			result, err := newLocalAppConfigFileEditor(db, overlayAcf).GetCompiledContent(ctx)
			Expect(err).ToNot(HaveOccurred())

			// Compare the result with the expected merged content
			expectedYAML := `global:
  image: myapp:v2.0
  env: production`

			equal, err := testutil.YAMLEqual(result, expectedYAML)
			Expect(err).ToNot(HaveOccurred())
			Expect(equal).To(BeTrue())
		})

		Context("when choosing the merge strategy", func() {
			compile := func() string {
				GinkgoHelper()
				normalAcf.Content = lo.ToPtr("a: 1\nb:\n")
				overlayAcf.OverlayContent = lo.ToPtr("a:\nc: 2\n")
				overlayAcf.BaseAppConfigFileID = &normalAcf.ID
				Expect(files.Replace(ctx, normalAcf, store.ByID(normalAcf.ID))).To(Succeed())
				Expect(files.Replace(ctx, overlayAcf, store.ByID(overlayAcf.ID))).To(Succeed())

				result, err := newLocalAppConfigFileEditor(db, overlayAcf).GetCompiledContent(ctx)
				Expect(err).ToNot(HaveOccurred())
				return result
			}

			DescribeTable("should pick the strategy by the framework of the app",
				func(appType, framework, language, expected string) {
					app := &bkmsapp.Application{
						ID:          appID,
						Name:        appID,
						WorkspaceID: "test-ws",
						Type:        appType,
						Framework:   framework,
						Language:    language,
					}
					Expect(testutil.NewStore(GinkgoT(), bkmsapp.AppMeta).Create(ctx, app)).To(Succeed())

					expectYAMLEqual(compile(), expected)
				},
				Entry(
					"bkmsApp with trpc framework",
					appruntime.AppTypeBKMSApp,
					appruntime.FrameworkTRPC,
					appruntime.LanguageGo,
					"a: null\nb: null\nc: 2",
				),
				Entry(
					"bkmsApp with taf framework",
					appruntime.AppTypeBKMSApp,
					appruntime.FrameworkTAF,
					appruntime.LanguageCpp,
					"a: null\nb: null\nc: 2",
				),
				Entry("bkmsApp with blank framework",
					appruntime.AppTypeBKMSApp, appruntime.FrameworkBlank, appruntime.LanguageGo, "c: 2"),
				Entry("helm app", appruntime.AppTypeHelm, "", "", "c: 2"),
				Entry("agones app", appruntime.AppTypeAgones, "", "", "c: 2"),
				Entry("app with an invalid stack",
					appruntime.AppTypeBKMSApp, appruntime.FrameworkTAF, appruntime.LanguageGo, "c: 2"),
			)

			It("should use the strategic merge when the app does not exist", func() {
				expectYAMLEqual(compile(), "c: 2")
			})
		})

		It("should return error when Content is nil", func() {
			normalAcf.Content = nil

			_, err := newLocalAppConfigFileEditor(nil, normalAcf).GetCompiledContent(ctx)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("app config file content is empty"))
		})
	})
})

var _ = Describe("BSCP Editor", func() {
	var appID string
	var normalAcf, overlayAcf *AppConfigFile

	BeforeEach(func() {
		appID = "test-app-" + stringx.Random(6)

		normalAcf = &AppConfigFile{
			AppID: appID,
			Type:  AppConfigFileTypeNormal,
			VersionedContent: VersionedContent{
				ContentSourceType: ContentSourceTypeBSCP,
			},
		}
		overlayAcf = &AppConfigFile{
			AppID: appID,
			Type:  AppConfigFileTypeOverlay,
			VersionedContent: VersionedContent{
				ContentSourceType: ContentSourceTypeBSCP,
			},
		}
	})

	Context("GetEditableContentField", func() {
		It("should return OverlayContent for normal file", func() {
			field := newBSCPAppConfigFileEditor(nil, normalAcf).GetEditableContentField()
			Expect(field).To(Equal(EditableContentFieldOverlayContent))
		})
		It("should return None for overlay file", func() {
			field := newBSCPAppConfigFileEditor(nil, overlayAcf).GetEditableContentField()
			Expect(field).To(Equal(EditableContentFieldNone))
		})
	})

	Context("SetContent", func() {
		It("should fail for normal file", func() {
			err := newBSCPAppConfigFileEditor(nil, normalAcf).SetContent("test: content")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unable to set content"))
		})
		It("should fail for overlay file", func() {
			err := newBSCPAppConfigFileEditor(nil, overlayAcf).SetContent("test: content")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unable to set content"))
		})
	})

	Context("SetOverlayContent", func() {
		It("should success for normal file", func() {
			err := newBSCPAppConfigFileEditor(nil, normalAcf).SetOverlayContent("overlay: true")
			Expect(err).To(Not(HaveOccurred()))
			Expect(normalAcf.OverlayContent).To(Equal(lo.ToPtr("overlay: true")))
		})
		It("should success for overlay file", func() {
			err := newBSCPAppConfigFileEditor(nil, overlayAcf).SetOverlayContent("overlay: true")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("only normal app config file can set overlay content"))
		})
	})
})
