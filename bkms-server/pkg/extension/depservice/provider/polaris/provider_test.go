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

package polaris

import (
	"context"
	"net/http"
	"strings"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/h2non/gock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/types"
)

var _ = Describe("Test polaris provider", func() {
	var planConfig map[string]any
	var p *Provider
	var ctx context.Context
	var testURL string

	BeforeEach(func() {
		testURL = "http://foo.example.com:8080"
		ctx = context.Background()
		planConfig = map[string]any{
			"baseUrl": testURL,
		}
		p, _ = NewProvider(planConfig)
		// 拦截 provider 的自定义 HTTP client，使 gock 能够 mock 请求
		gock.InterceptClient(p.httpCli)
	})

	AfterEach(func() {
		gock.RestoreClient(p.httpCli)
		gock.Off()
	})

	It("test create instance", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			token := stringx.Random(12)
			gock.New(testURL).
				Post("/naming/v1/services").
				Reply(200).
				JSON(map[string]any{"responses": []map[string]any{{"service": map[string]any{"token": token}}}})

			result, err := p.CreateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				&CreateParams{
					PolarisName:      "test-service",
					PolarisNamespace: "test-namespace",
					Owners:           "test-user1,test-user2",
				},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.InstConfig["token"]).To(Equal(token))
			Expect(result.Credentials["token"]).To(Equal(token))
		})
	})

	It("test delete instance", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Post("/naming/v1/services/delete").
				Reply(200).
				JSON(map[string]any{})

			_, err := p.DeleteInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("test delete instance with incomplete config is no-op", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			result, err := p.DeleteInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Async).To(BeFalse())
		})
	})

	It("test create error from polaris api", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Post("/naming/v1/services").
				Reply(500).
				JSON(map[string]any{"info": "internal server error"})

			_, err := p.CreateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				&CreateParams{
					PolarisName:      "test-service",
					PolarisNamespace: "test-namespace",
					Owners:           "test-user",
				},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("internal server error"))
		})
	})

	DescribeTable("identifies duplicate services in create responses",
		func(status int, body string, duplicate bool) {
			gock.New(testURL).Post("/naming/v1/services").Reply(status).BodyString(body)

			_, err := p.CreateInstance(ctx, "test-inst", nil, &CreateParams{
				PolarisName:      "orders",
				PolarisNamespace: "Test",
			})
			Expect(err).To(HaveOccurred())
			var exists *ServiceAlreadyExistsError
			Expect(errors.As(err, &exists)).To(Equal(duplicate))
		},
		Entry("uses the code regardless of language", 400, `{"code":400201,"info":"资源已存在"}`, true),
		Entry("checks the single item in a batch", 400, `{"responses":[{"code":400201}]}`, true),
		Entry("accepts the exact message without a code", 409, `{"info":"existed resource"}`, true),
		Entry("respects a different code", 400, `{"code":400120,"info":"existed resource"}`, false),
		Entry("ignores unrelated conflicts", 409, `{"info":"another conflict"}`, false),
		Entry("ignores malformed JSON", 400, `{"code":400201`, false),
		Entry("preserves server failures", 500, `{"code":400201,"info":"existed resource"}`, false),
	)

	It("test create missing required params", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			_, err := p.CreateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				&CreateParams{},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("PolarisName"))
		})
	})

	It("test new provider missing baseUrl", func() {
		_, err := NewProvider(map[string]any{})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("baseUrl is required"))
	})

	It("test update instance owners", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Put("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"token":     "test-token",
					"owners":    "lisi,wangwu",
				}}).
				Reply(200).
				JSON(map[string]any{})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{Owners: "lisi,wangwu"},
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("test update instance polaris api error", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Put("/naming/v1/services").
				Reply(500).
				JSON(map[string]any{"info": "invalid owners"})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{Owners: "bad"},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("invalid owners"))
		})
	})

	It("test update instance missing required params", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("owners or metadata is required"))
		})
	})

	It("test create instance with metadata", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			token := stringx.Random(12)
			gock.New(testURL).
				Post("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"owners":    "test-user",
					"metadata": map[string]string{
						"internal-enable-dynamic-weight": "true",
					},
				}}).
				Reply(200).
				JSON(map[string]any{"responses": []map[string]any{{"service": map[string]any{"token": token}}}})

			result, err := p.CreateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				&CreateParams{
					PolarisName:      "test-service",
					PolarisNamespace: "test-namespace",
					Owners:           "test-user",
					Metadata:         map[string]string{"internal-enable-dynamic-weight": "true"},
				},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.InstConfig["token"]).To(Equal(token))
		})
	})

	It("test update instance merges metadata", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				MatchParam("name", "test-service").
				MatchParam("namespace", "test-namespace").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"metadata":  map[string]string{"keep": "yes", "old": "1"},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"token":     "test-token",
					"owners":    "lisi",
					"metadata":  map[string]string{"keep": "yes", "new": "2"},
				}}).
				Reply(200).
				JSON(map[string]any{})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{
					Owners:               "lisi",
					Metadata:             map[string]string{"new": "2"},
					MetadataKeysToDelete: []string{"old"},
				},
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("test get remote service succeeds", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				MatchParam("name", "test-service").
				MatchParam("namespace", "test-namespace").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"owners":    "alice,bob",
						"ports":     "8080",
						"comment":   "imported",
						"token":     "secret-should-not-return",
						"metadata":  map[string]string{},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"token":     "test-token",
				}}).
				Reply(200).
				JSON(map[string]any{})

			svc, err := p.GetAndValidateService(ctx, "test-service", "test-namespace", "test-token")
			Expect(err).NotTo(HaveOccurred())
			Expect(svc.Name).To(Equal("test-service"))
			Expect(svc.Namespace).To(Equal("test-namespace"))
			Expect(svc.Owners).To(Equal("alice,bob"))
			Expect(svc.Ports).To(Equal("8080"))
			Expect(svc.Comment).To(Equal("imported"))
		})
	})

	It("test get remote service when service is missing", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				Reply(200).
				JSON(map[string]any{"services": []map[string]any{}})

			_, err := p.GetAndValidateService(ctx, "test-service", "test-namespace", "test-token")
			Expect(err).To(MatchError(ErrServiceNotFound))
		})
	})

	It("test get remote service when token is rejected", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"metadata":  map[string]string{},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				Reply(401).
				JSON(map[string]any{"info": "invalid token"})

			_, err := p.GetAndValidateService(ctx, "test-service", "test-namespace", "bad-token")
			Expect(err).To(MatchError(ErrUnauthorized))
			Expect(err.Error()).To(ContainSubstring("invalid token"))
		})
	})

	It("test get remote service when polaris is unavailable", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				Reply(500).
				JSON(map[string]any{"info": "internal error"})

			_, err := p.GetAndValidateService(ctx, "test-service", "test-namespace", "test-token")
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, ErrUnauthorized)).To(BeFalse())
			Expect(err.Error()).To(ContainSubstring("internal error"))
		})
	})

	It("test get remote service returns weight factor metadata", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				MatchParam("name", "test-service").
				MatchParam("namespace", "test-namespace").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"metadata": map[string]string{
							"internal-enable-dynamic-weight": "true",
							"internal-dynamic-weight-config": `{"func":"linear"}`,
						},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				Reply(200).
				JSON(map[string]any{})

			svc, err := p.GetAndValidateService(ctx, "test-service", "test-namespace", "test-token")
			Expect(err).NotTo(HaveOccurred())
			Expect(svc.Metadata).To(HaveKeyWithValue("internal-enable-dynamic-weight", "true"))
		})
	})

	It("test update instance omits owners when not provided", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				MatchParam("name", "test-service").
				MatchParam("namespace", "test-namespace").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"metadata":  map[string]string{},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"token":     "test-token",
					"metadata":  map[string]string{"k": "v"},
				}}).
				Reply(200).
				JSON(map[string]any{})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{Metadata: map[string]string{"k": "v"}},
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("test update instance deletes metadata keys leaving empty map", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				MatchParam("name", "test-service").
				MatchParam("namespace", "test-namespace").
				Reply(200).
				JSON(map[string]any{
					"services": []map[string]any{{
						"name":      "test-service",
						"namespace": "test-namespace",
						"metadata": map[string]string{
							"internal-enable-dynamic-weight": "true",
						},
					}},
				})
			gock.New(testURL).
				Put("/naming/v1/services").
				JSON([]map[string]any{{
					"name":      "test-service",
					"namespace": "test-namespace",
					"token":     "test-token",
					"owners":    "lisi",
					"metadata":  map[string]string{},
				}}).
				Reply(200).
				JSON(map[string]any{})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{
					Owners:               "lisi",
					MetadataKeysToDelete: []string{"internal-enable-dynamic-weight"},
				},
			)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	It("test update instance get metadata failure", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Get("/naming/v1/services").
				Reply(500).
				JSON(map[string]any{"info": "query failed"})

			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&UpdateParams{
					Owners:   "lisi",
					Metadata: map[string]string{"k": "v"},
				},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("query failed"))
		})
	})

	It("test mergeServiceMetadata overlays then deletes", func() {
		merged := mergeServiceMetadata(
			map[string]string{"keep": "yes", "old": "1"},
			map[string]string{"new": "2"},
			[]string{"old"},
		)
		Expect(merged).To(Equal(map[string]string{"keep": "yes", "new": "2"}))
	})

	Context("with an access point token", func() {
		var apConfig map[string]any
		var apProvider *Provider

		BeforeEach(func() {
			apConfig = (&Config{BaseURL: testURL, Token: "ap-token", Untrusted: true}).ToMap()
			var err error
			apProvider, err = NewProvider(apConfig)
			Expect(err).NotTo(HaveOccurred())
			gock.InterceptClient(apProvider.httpCli)
			DeferCleanup(gock.RestoreClient, apProvider.httpCli)
		})

		createParams := func() *CreateParams {
			return &CreateParams{
				PolarisName:      "test-service",
				PolarisNamespace: "test-namespace",
				Owners:           "test-user",
				AccessPointID:    "ap-1",
			}
		}

		It("should send the token header and record the access point in the inst config", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				defer gock.Off()

				gock.New(testURL).
					Post("/naming/v1/services").
					MatchHeader(polarisTokenHeader, "ap-token").
					Reply(200).
					JSON(map[string]any{"responses": []map[string]any{{"service": map[string]any{"token": "svc-token"}}}})

				result, err := apProvider.CreateInstance(
					ctx, "test-inst-id", &types.ServicePlanConfig{Config: apConfig}, createParams(),
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(gock.IsDone()).To(BeTrue())
				Expect(result.InstConfig["accessPointID"]).To(Equal("ap-1"))

				instCfg, err := ParseInstConfig(result.InstConfig)
				Expect(err).NotTo(HaveOccurred())
				Expect(instCfg.AccessPointID).To(Equal("ap-1"))
			})
		})

		It("should map 401 to ErrUnauthorized", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				defer gock.Off()

				gock.New(testURL).
					Post("/naming/v1/services").
					Reply(401).
					JSON(map[string]any{"code": 401000, "info": "invalid token"})

				_, err := apProvider.CreateInstance(
					ctx, "test-inst-id", &types.ServicePlanConfig{Config: apConfig}, createParams(),
				)
				Expect(err).To(MatchError(ErrUnauthorized))
			})
		})

		It("should not echo a response that is not from polaris", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				defer gock.Off()

				gock.New(testURL).
					Post("/naming/v1/services").
					Reply(500).
					BodyString("<html>internal secret page</html>")

				_, err := apProvider.CreateInstance(
					ctx, "test-inst-id", &types.ServicePlanConfig{Config: apConfig}, createParams(),
				)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not a polaris response"))
				Expect(err.Error()).NotTo(ContainSubstring("secret"))
			})
		})

		It("should echo a truncated polaris error info", func() {
			mockey.PatchConvey("test", GinkgoT(), func() {
				defer gock.Off()

				gock.New(testURL).
					Post("/naming/v1/services").
					Reply(400).
					JSON(map[string]any{"code": 400201, "info": strings.Repeat("x", maxUntrustedInfoLen+50)})

				_, err := apProvider.CreateInstance(
					ctx, "test-inst-id", &types.ServicePlanConfig{Config: apConfig}, createParams(),
				)
				Expect(err).To(HaveOccurred())
				var exists *ServiceAlreadyExistsError
				Expect(errors.As(err, &exists)).To(BeTrue())
				Expect(err.Error()).To(ContainSubstring("code 400201"))
				Expect(err.Error()).To(ContainSubstring(strings.Repeat("x", maxUntrustedInfoLen) + "..."))
				Expect(err.Error()).NotTo(ContainSubstring(strings.Repeat("x", maxUntrustedInfoLen+1)))
			})
		})
	})

	It("test requests without an access point token do not carry the token header", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			defer gock.Off()

			gock.New(testURL).
				Post("/naming/v1/services").
				AddMatcher(func(req *http.Request, _ *gock.Request) (bool, error) {
					return req.Header.Get(polarisTokenHeader) == "", nil
				}).
				Reply(200).
				JSON(map[string]any{"responses": []map[string]any{{"service": map[string]any{"token": "svc-token"}}}})

			result, err := p.CreateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				&CreateParams{PolarisName: "test-service", PolarisNamespace: "test-namespace", Owners: "test-user"},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(gock.IsDone()).To(BeTrue())
			Expect(result.InstConfig["accessPointID"]).To(BeEmpty())
		})
	})

	It("test update instance invalid params type", func() {
		mockey.PatchConvey("test", GinkgoT(), func() {
			err := p.UpdateInstance(
				ctx,
				"test-inst-id",
				&types.ServicePlanConfig{Config: planConfig},
				map[string]any{
					"polarisName":      "test-service",
					"polarisNamespace": "test-namespace",
					"token":            "test-token",
				},
				&CreateParams{},
			)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("*polaris.UpdateParams"))
		})
	})
})
