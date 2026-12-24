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

package client

import (
	"context"
	"net/http"
	"net/http/httptest"

	"github.com/go-resty/resty/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPA APIs", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var status int
	var response string
	var requestPath, requestMethod string

	BeforeEach(func() {
		status = http.StatusOK
		response = `{}`
		requestPath, requestMethod = "", ""
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestPath, requestMethod = r.URL.EscapedPath(), r.Method
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(response))
		}))
		cli = &SvcBasedClient{cli: resty.New().SetBaseURL(server.URL)}
	})
	AfterEach(func() { server.Close() })

	It("gets gpa config with status", func() {
		response = `{"data":{
			"name":"gpa-abc","appID":"app-1","envName":"prod",
			"minReplicas":1,"maxReplicas":5,"computeByLimits":true,"enabled":true,
			"metrics":[{"resource":"cpu","averageUtilization":70}],
			"timeRanges":[{"desiredReplicas":3,"schedule":"0 9 * * *","enabled":true,"remark":"day"}],
			"createdAt":"2026-12-01T00:00:00Z","updatedAt":"2026-12-02T00:00:00Z",
			"status":{"currentReplicas":2,"desiredReplicas":3,"lastScaleTime":"2026-12-24T10:00:00Z",
				"phase":"Active","statusMessage":""}
		}}`

		cfg, err := cli.GetAppEnvGPAConfig(context.Background(), "app-1", "prod")
		Expect(err).NotTo(HaveOccurred())
		Expect(requestMethod).To(Equal(http.MethodGet))
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/apps/app-1/envs/prod/autoscaler"))
		Expect(cfg.Name).To(Equal("gpa-abc"))
		Expect(cfg.MinReplicas).To(Equal(int32(1)))
		Expect(cfg.MaxReplicas).To(Equal(int32(5)))
		Expect(cfg.ComputeByLimits).To(BeTrue())
		Expect(cfg.Enabled).To(BeTrue())
		Expect(cfg.Metrics).To(Equal([]GPAMetric{{Resource: "cpu", AverageUtilization: 70}}))
		Expect(cfg.TimeRanges).To(Equal([]GPATimeRange{
			{DesiredReplicas: 3, Schedule: "0 9 * * *", Enabled: true, Remark: "day"},
		}))
		Expect(cfg.Status).NotTo(BeNil())
		Expect(cfg.Status.Phase).To(Equal("Active"))
		Expect(cfg.Status.CurrentReplicas).To(Equal(int32(2)))
	})

	It("keeps status nil when the CR is absent", func() {
		response = `{"data":{"name":"gpa-abc","enabled":false,"minReplicas":1,"maxReplicas":2,"status":null}}`

		cfg, err := cli.GetAppEnvGPAConfig(context.Background(), "app-1", "prod")
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Enabled).To(BeFalse())
		Expect(cfg.Status).To(BeNil())
	})

	It("escapes path parameters", func() {
		response = `{"data":{"name":"gpa-abc"}}`

		_, err := cli.GetAppEnvGPAConfig(context.Background(), "app/1", "env 1")
		Expect(err).NotTo(HaveOccurred())
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/apps/app%2F1/envs/env%201/autoscaler"))
	})

	It("returns ErrGPAConfigNotFound on 404", func() {
		status = http.StatusNotFound
		response = `{"error":{"code":"NOT_FOUND","message":"gpa config not found"}}`

		cfg, err := cli.GetAppEnvGPAConfig(context.Background(), "app-1", "prod")
		Expect(err).To(MatchError(ErrGPAConfigNotFound))
		Expect(cfg).To(BeNil())
	})

	It("returns api error on other failures", func() {
		status = http.StatusForbidden
		response = `{"error":{"code":"FORBIDDEN","message":"no permission"}}`

		cfg, err := cli.GetAppEnvGPAConfig(context.Background(), "app-1", "prod")
		Expect(err).To(HaveOccurred())
		Expect(err).NotTo(MatchError(ErrGPAConfigNotFound))
		Expect(err.Error()).To(ContainSubstring("get gpa config"))
		Expect(cfg).To(BeNil())
	})
})
