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

package bcs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/bytedance/mockey"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
)

var _ = Describe("BCS API Client", func() {
	var cli Client
	var ctx context.Context

	var originCfg *config.Config

	BeforeEach(func() {
		ctx = context.Background()
		originCfg = config.G
		config.G = &config.Config{
			BkApp: config.BkAppConfig{Code: "foo", Secret: "bar"},
		}

		cli, _ = New(auth.NewUserByID("foo"))
	})

	AfterEach(func() {
		config.G = originCfg
	})

	It("list authorized projects", func() {
		PatchConvey("test", GinkgoT(), func() {
			projectID1 := uuid.New().String()
			projectCode1 := stringx.Random(6)
			projectName1 := stringx.Random(6)
			BizID1 := stringx.Random(6)
			Description1 := stringx.Random(6)

			projectID2 := uuid.New().String()
			projectName2 := stringx.Random(6)
			projectCode2 := stringx.Random(6)
			BizID2 := stringx.Random(6)

			resultJson := fmt.Sprintf(`
{"data": {"total": 2, "results": 
[{"projectID": "%s", "projectCode": "%s", "name": "%s", "businessID": "%s", "isOffline": false, "description": "%s"},
{"projectID": "%s", "projectCode": "%s", "name": "%s", "businessID": "%s", "isOffline": true}]
}}`, projectID1, projectCode1, projectName1, BizID1, Description1, projectID2, projectCode2, projectName2, BizID2)
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			projects, err := cli.ListAuthorizedProjects(ctx)
			Expect(err).To(BeNil())

			Expect(len(projects)).To(Equal(2))

			Expect(projects[0]).To(Equal(Project{
				ID:          projectID1,
				Code:        projectCode1,
				Name:        projectName1,
				BizID:       BizID1,
				Description: Description1,
				IsOffline:   false,
			}))

			Expect(projects[1]).To(Equal(Project{
				ID:          projectID2,
				Code:        projectCode2,
				Name:        projectName2,
				BizID:       BizID2,
				Description: "",
				IsOffline:   true,
			}))
		})
	})

	It("create project", func() {
		PatchConvey("test", GinkgoT(), func() {
			projectID := uuid.New().String()
			projectCode := stringx.Random(6)
			projectName := stringx.Random(6)
			bizID := stringx.Random(6)

			resultJson := fmt.Sprintf(
				`{"data": {"projectID": "%s","projectCode": "%s","name": "%s","kind": "k8s","businessID": "%s","isOffline": false}}`,
				projectID,
				projectCode,
				projectName,
				bizID,
			)
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			project, err := cli.CreateProject(ctx, CreateProjectInput{
				Name:        projectName,
				ProjectCode: projectCode,
				Kind:        "k8s",
				BusinessID:  bizID,
			})
			Expect(err).To(BeNil())
			Expect(*project).To(Equal(Project{
				ID:        projectID,
				Code:      projectCode,
				Name:      projectName,
				Kind:      "k8s",
				BizID:     bizID,
				IsOffline: false,
			}))
		})
	})

	It("get project", func() {
		PatchConvey("test", GinkgoT(), func() {
			projectID := uuid.New().String()
			projectCode := stringx.Random(6)
			projectName := stringx.Random(6)
			BizID := stringx.Random(6)
			Description := stringx.Random(6)

			resultJson := fmt.Sprintf(
				`{"data": {"projectID": "%s","projectCode": "%s","name": "%s","businessID": "%s","isOffline": false,"description": "%s"}}`,
				projectID,
				projectCode,
				projectName,
				BizID,
				Description,
			)
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			project, err := cli.GetProject(ctx, projectCode)
			Expect(err).To(BeNil())

			Expect(*project).To(Equal(Project{
				ID:          projectID,
				Code:        projectCode,
				Name:        projectName,
				BizID:       BizID,
				Description: Description,
				IsOffline:   false,
			}))
		})
	})

	It("get project does not treat http-level errors as project not found", func() {
		PatchConvey("test", GinkgoT(), func() {
			Mock((*ApiClient).handleOperation).
				Return(nil, errors.New("call bcs api get_project failed, http code: 404, err: page not found")).
				Build()

			_, err := cli.GetProject(ctx, "missing")
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, ErrProjectNotFound)).To(BeFalse())
		})
	})

	It("get project does not treat other business codes as project not found", func() {
		PatchConvey("test", GinkgoT(), func() {
			Mock((*ApiClient).handleOperation).Return(nil, &apiError{
				Code:    40403,
				Message: "项目不存在或无权限",
			}).Build()

			_, err := cli.GetProject(ctx, "missing")
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, ErrProjectNotFound)).To(BeFalse())
		})
	})

	DescribeTable("get project maps business not found error to project not found",
		func(code int, message string) {
			PatchConvey("test", GinkgoT(), func() {
				Mock((*ApiClient).handleOperation).Return(nil, &apiError{
					Code:    code,
					Message: message,
				}).Build()

				_, err := cli.GetProject(ctx, "missing")
				Expect(errors.Is(err, ErrProjectNotFound)).To(BeTrue())
			})
		},
		Entry("returned by bcs-project-manager", 40404, "项目不存在"),
		Entry("forwarded by bcs-api-gateway", 1405516, "project is not exists"),
	)

	It("get project returns error when data is empty", func() {
		PatchConvey("test", GinkgoT(), func() {
			Mock((*ApiClient).handleOperation).Return(map[string]any{}, nil).Build()

			_, err := cli.GetProject(ctx, "missing")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("empty"))
		})
	})

	It("list clusters by project", func() {
		PatchConvey("test", GinkgoT(), func() {
			projectID := uuid.New().String()

			clusterID1 := stringx.Random(6)
			clusterName1 := stringx.Random(6)
			clusterType1 := stringx.Random(6)
			clusterDesc1 := stringx.Random(6)
			clusterStatus1 := stringx.Random(6)
			clusterEnv1 := stringx.Random(6)

			clusterID2 := stringx.Random(6)
			clusterName2 := stringx.Random(6)
			clusterType2 := stringx.Random(6)
			clusterDesc2 := stringx.Random(6)
			clusterStatus2 := stringx.Random(6)
			clusterEnv2 := stringx.Random(6)

			clusterID3 := stringx.Random(6)
			clusterName3 := stringx.Random(6)
			clusterType3 := stringx.Random(6)
			clusterDesc3 := stringx.Random(6)
			clusterStatus3 := stringx.Random(6)
			clusterEnv3 := stringx.Random(6)

			// 创建三个集群数据, 2个 k8s 集群, 1个 非 k8s 集群
			resultJson := fmt.Sprintf(`
{"data": 
[{"clusterID": "%s", "clusterName": "%s", "clusterType": "%s", "description": "%s", "status": "%s", "environment": "%s", "engineType": "k8s"}, 
{"clusterID": "%s", "clusterName": "%s", "clusterType": "%s", "description": "%s", "status": "%s", "environment": "%s", "engineType": "k8s"},
{"clusterID": "%s", "clusterName": "%s", "clusterType": "%s", "description": "%s", "status": "%s", "environment": "%s", "engineType": "mesos"}]
}`,
				clusterID1,
				clusterName1,
				clusterType1,
				clusterDesc1,
				clusterStatus1,
				clusterEnv1,
				clusterID2,
				clusterName2,
				clusterType2,
				clusterDesc2,
				clusterStatus2,
				clusterEnv2,
				clusterID3,
				clusterName3,
				clusterType3,
				clusterDesc3,
				clusterStatus3,
				clusterEnv3,
			)

			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			clusters, err := cli.ListClustersByProject(ctx, projectID)
			Expect(err).To(BeNil())

			// 只有 engineType 为 k8s 的集群才会返回, 因此过滤掉非 k8s 的集群
			Expect(clusters).To(HaveLen(2))

			Expect(clusters[0]).To(Equal(Cluster{
				ID:          clusterID1,
				Name:        clusterName1,
				Type:        clusterType1,
				Description: clusterDesc1,
				Status:      clusterStatus1,
				Environment: clusterEnv1,
			}))

			Expect(clusters[1]).To(Equal(Cluster{
				ID:          clusterID2,
				Name:        clusterName2,
				Type:        clusterType2,
				Description: clusterDesc2,
				Status:      clusterStatus2,
				Environment: clusterEnv2,
			}))
		})
	})

	It("list namespaces by cluster", func() {
		namespace1 := stringx.Random(6)
		namespace2 := stringx.Random(6)

		resultJson := fmt.Sprintf(
			`{"data": [{"name": "%s", "status": "Active"}, {"name": "%s", "status": "Active"}]}`,
			namespace1,
			namespace2,
		)
		result := make(map[string]any)
		Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
		Mock((*ApiClient).handleOperation).Return(result, nil).Build()

		namespaces, err := cli.ListNamespacesByCluster(ctx, uuid.New().String(), stringx.Random(6))
		Expect(err).To(BeNil())
		Expect(namespaces).To(HaveLen(2))
		Expect(namespaces[0].Name).To(Equal(namespace1))
		Expect(namespaces[1].Name).To(Equal(namespace2))
	})

	It("list user tokens", func() {
		PatchConvey("test", GinkgoT(), func() {
			token1 := stringx.Random(32)
			token2 := stringx.Random(32)

			resultJson := fmt.Sprintf(`
{"data": [
{"token": "%s", "status": 1, "expired_at": null},
{"token": "%s", "status": 0, "expired_at": "2025-01-01"}
]}`, token1, token2)
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			tokens, err := cli.ListUserTokens(ctx)
			Expect(err).To(BeNil())
			Expect(tokens).To(HaveLen(2))

			Expect(tokens[0].Token).To(Equal(token1))
			Expect(tokens[0].Status).To(Equal(1))
			Expect(tokens[0].ExpiredAt).To(BeNil())

			Expect(tokens[1].Token).To(Equal(token2))
			Expect(tokens[1].Status).To(Equal(0))
			Expect(tokens[1].ExpiredAt).NotTo(BeNil())
			Expect(*tokens[1].ExpiredAt).To(Equal("2025-01-01"))
		})
	})

	It("list user tokens returns empty when no tokens", func() {
		PatchConvey("test", GinkgoT(), func() {
			resultJson := `{"data": []}`
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			tokens, err := cli.ListUserTokens(ctx)
			Expect(err).To(BeNil())
			Expect(tokens).To(BeEmpty())
		})
	})

	It("list clusters by project parses networkSettings", func() {
		PatchConvey("test", GinkgoT(), func() {
			resultJson := `{"data": [{
				"clusterID": "BCS-K8S-001",
				"clusterName": "prod-cluster",
				"clusterType": "single",
				"engineType": "k8s",
				"status": "RUNNING",
				"networkSettings": {
					"maxServiceNum": 4096,
					"serviceIPv4CIDR": "172.16.0.0/20"
				}
			}]}`
			result := make(map[string]any)
			Expect(json.Unmarshal([]byte(resultJson), &result)).To(BeNil())
			Mock((*ApiClient).handleOperation).Return(result, nil).Build()

			clusters, err := cli.ListClustersByProject(ctx, "proj-1")
			Expect(err).To(BeNil())
			Expect(clusters).To(HaveLen(1))
			Expect(clusters[0].NetworkSettings).To(Equal(ClusterNetworkSettings{
				MaxServiceNum:   4096,
				ServiceIPv4CIDR: "172.16.0.0/20",
			}))
		})
	})

	Describe("GetClusterOverview", func() {
		query := func(status int, body string) (*ClusterOverview, error) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer GinkgoRecover()
				Expect(r.Method).To(Equal(http.MethodGet))
				Expect(r.URL.Path).To(Equal("/prod/monitor/api/metrics/projects/demo/clusters/BCS-K8S-1/overview"))
				Expect(r.Header.Get("X-Bcs-Username")).To(Equal("admin"))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			config.G.BkPlatUrls.BkApiUrlTmpl = srv.URL
			config.G.BkApiStages.BCS = "prod"
			client, err := New(auth.NewUserByID("admin"))
			Expect(err).NotTo(HaveOccurred())
			return client.GetClusterOverview(ctx, "demo", "BCS-K8S-1")
		}

		const validOverview = `{"code":0,"result":false,"data":{
				"cpu_usage":{"total":"8.125","request":"2","used":"0"},
				"memory_usage":{"total_bytes":"1024","request_bytes":"256","used_bytes":"128"}
			}}`

		It("accepts code zero with result false and preserves numeric zero", func() {
			got, err := query(200, validOverview)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.CPU.Total).To(Equal(8.125))
			Expect(got.CPU.Request).To(Equal(2.0))
			Expect(got.CPU.Used).To(BeZero())
			Expect(got.MemoryBytes).To(Equal(OverviewUsage{Total: 1024, Request: 256, Used: 128}))
		})

		DescribeTable("rejects a single invalid overview field", func(resource, field, value string) {
			var response struct {
				Code int                          `json:"code"`
				Data map[string]map[string]string `json:"data"`
			}
			Expect(json.Unmarshal([]byte(validOverview), &response)).To(Succeed())
			response.Data[resource][field] = value
			body, err := json.Marshal(response)
			Expect(err).NotTo(HaveOccurred())
			_, err = query(200, string(body))
			Expect(err).To(MatchError(ContainSubstring(resource)))
			Expect(err).To(MatchError(ContainSubstring("missing or invalid " + strings.TrimSuffix(field, "_bytes"))))
		},
			Entry("empty CPU request", "cpu_usage", "request", ""),
			Entry("non-numeric CPU total", "cpu_usage", "total", "invalid"),
			Entry("non-finite CPU usage", "cpu_usage", "used", "NaN"),
			Entry("empty memory total", "memory_usage", "total_bytes", ""),
			Entry("infinite memory request", "memory_usage", "request_bytes", "+Inf"),
			Entry("invalid memory usage", "memory_usage", "used_bytes", "invalid"),
		)

		It("rejects HTTP failures, business errors and incomplete responses", func() {
			_, err := query(403, `{"code":403}`)
			var failure *MonitorError
			Expect(errors.As(err, &failure)).To(BeTrue())
			Expect(failure.StatusCode).To(Equal(403))
			for _, body := range []string{
				`{"code":1,"message":"failed"}`, `{"code":0,"data":null}`, `{"data":{}}`,
			} {
				_, err = query(200, body)
				Expect(err).To(HaveOccurred())
			}
		})
	})

	It("preserves monitor HTTP status for error classification", func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"status":"error","error":"denied"}`))
		}))
		defer srv.Close()
		config.G.BkPlatUrls.BkApiUrlTmpl = srv.URL
		config.G.BkApiStages.BCS = "prod"
		client, err := New(auth.NewUserByID("admin"))
		Expect(err).NotTo(HaveOccurred())
		_, err = client.MonitorQuery(ctx, "demo", "up")
		var failure *MonitorError
		Expect(errors.As(err, &failure)).To(BeTrue())
		Expect(failure.StatusCode).To(Equal(http.StatusForbidden))
	})

	It("monitor query sends form-encoded promql with project code header and parses samples", func() {
		var gotProjectCode, gotContentType, gotQuery string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.Method).To(Equal(http.MethodPost))
			Expect(r.URL.Path).To(Equal("/prod/v4/monitor/query/api/v1/query"))
			gotProjectCode = r.Header.Get("X-Tenant-Project-Code")
			gotContentType = r.Header.Get("Content-Type")
			Expect(r.ParseForm()).To(Succeed())
			gotQuery = r.PostForm.Get("query")

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"status": "success",
				"data": {
					"resultType": "vector",
					"result": [
						{"metric": {"namespace": "ns-a", "phase": "Running"}, "value": [1798018907.631, "12"]},
						{"metric": {"namespace": "ns-b", "phase": "Failed"}, "value": [1798018907.631, "NaN"]},
						{"value": [1798018907.631]},
						{"value": [1798018907.631, "invalid"]},
						{"value": [1798018907.631, "+Inf"]}
					]
				}
			}`))
		}))
		defer srv.Close()

		config.G = &config.Config{
			BkApp:       config.BkAppConfig{Code: "bkms", Secret: "secret"},
			BkPlatUrls:  config.BkPlatUrlsConfig{BkApiUrlTmpl: srv.URL},
			BkApiStages: config.BkApiStagesConfig{BCS: "prod"},
		}
		client, err := New(auth.NewUserByID("admin"))
		Expect(err).To(BeNil())

		samples, err := client.MonitorQuery(
			ctx,
			"bkms-demo",
			`count by (namespace, phase) (kube_pod_status_phase == 1)`,
		)
		Expect(err).To(BeNil())
		Expect(gotProjectCode).To(Equal("bkms-demo"))
		Expect(gotContentType).To(ContainSubstring("application/x-www-form-urlencoded"))
		Expect(gotQuery).To(Equal(`count by (namespace, phase) (kube_pod_status_phase == 1)`))
		Expect(samples).To(HaveLen(1))
		Expect(samples[0].Metric["namespace"]).To(Equal("ns-a"))
		Expect(samples[0].Value).To(Equal(12.0))
	})
})
