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
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/go-resty/resty/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Environment APM Telemetry APIs", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var status int
	var response string
	var requestPath, requestMethod string
	var requestBody map[string]any

	BeforeEach(func() {
		status = http.StatusOK
		response = `{}`
		requestPath, requestMethod = "", ""
		requestBody = nil
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestPath, requestMethod = r.URL.Path, r.Method
			if r.Method == http.MethodPut {
				Expect(json.NewDecoder(r.Body).Decode(&requestBody)).To(Succeed())
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(response))
		}))
		cli = &SvcBasedClient{cli: resty.New().SetBaseURL(server.URL)}
	})
	AfterEach(func() { server.Close() })

	It("gets environment APM telemetry status", func() {
		response = `{"data":{
			"apmID":"1001","apmName":"staging",
			"metricEnabled":true,"logEnabled":false,"traceEnabled":true,"profilingEnabled":false,
			"associatedEnvs":[{"envID":"env-1","envName":"staging"}]
		}}`

		telemetry, err := cli.GetEnvApmTelemetry(context.Background(), "env-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(requestMethod).To(Equal(http.MethodGet))
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/envs/env-1/bkmonitor/apm/telemetry"))
		Expect(telemetry.ApmID).To(Equal("1001"))
		Expect(telemetry.ApmName).To(Equal("staging"))
		Expect(telemetry.MetricEnabled).To(BeTrue())
		Expect(telemetry.LogEnabled).To(BeFalse())
		Expect(telemetry.TraceEnabled).To(BeTrue())
		Expect(telemetry.ProfilingEnabled).To(BeFalse())
		Expect(telemetry.AssociatedEnvs).To(HaveLen(1))
		Expect(telemetry.AssociatedEnvs[0].EnvName).To(Equal("staging"))
	})

	It("updates environment APM telemetry status", func() {
		response = `{"data":{
			"type":"profiling","enabled":true,"changed":true,
			"telemetry":{"apmID":"1001","apmName":"staging","metricEnabled":true,
				"logEnabled":true,"traceEnabled":true,"profilingEnabled":true,"associatedEnvs":[]}
		}}`

		result, err := cli.UpdateEnvApmTelemetry(
			context.Background(), "env-1", UpdateEnvApmTelemetryBody{Type: "profiling", Enabled: true},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(requestMethod).To(Equal(http.MethodPut))
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/envs/env-1/bkmonitor/apm/telemetry"))
		Expect(requestBody).To(Equal(map[string]any{"type": "profiling", "enabled": true}))
		Expect(result.Type).To(Equal("profiling"))
		Expect(result.Enabled).To(BeTrue())
		Expect(result.Changed).To(BeTrue())
		Expect(result.Telemetry).NotTo(BeNil())
		Expect(result.Telemetry.ProfilingEnabled).To(BeTrue())
	})

	It("preserves monitor rejection reason from server error response", func() {
		status = http.StatusBadRequest
		response = `{"error":{"code":"INVALID_REQUEST","message":"BK-Monitor rejected the operation: profiling is not allowed"}}`

		_, err := cli.UpdateEnvApmTelemetry(
			context.Background(), "env-1", UpdateEnvApmTelemetryBody{Type: "profiling", Enabled: true},
		)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("profiling is not allowed"))
	})

	It("returns error when environment has no APM bound", func() {
		status = http.StatusNotFound
		response = `{"error":{"code":"NOT_FOUND","message":"apm not found for environment env-1"}}`

		_, err := cli.GetEnvApmTelemetry(context.Background(), "env-1")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("[404]"))
		Expect(err.Error()).To(ContainSubstring("apm not found"))
	})
})

var _ = Describe("Workspace APM List API", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var status int
	var response string
	var requestPath, requestMethod string

	BeforeEach(func() {
		status = http.StatusOK
		response = `{"data":{"count":"0","results":[]}}`
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestPath, requestMethod = r.URL.Path, r.Method
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(response))
		}))
		cli = &SvcBasedClient{cli: resty.New().SetBaseURL(server.URL)}
	})
	AfterEach(func() { server.Close() })

	It("lists workspace APMs with associated environments", func() {
		response = `{"data":{"count":"1","results":[{
			"apmID":"1001","type":"staging","bkBizID":"-2001","token":"token-1",
			"name":"staging","description":"desc","creator":"tester","createdAt":"2026-01-01T00:00:00Z",
			"metricReady":true,"traceReady":true,"logReady":true,"profilingReady":false,
			"metricEnabled":true,"traceEnabled":true,"logEnabled":false,"profilingEnabled":false,
			"associatedEnvs":[{"envID":"env-1","envName":"staging"}]
		}]}}`

		apms, err := cli.ListWorkspaceApms(context.Background(), "ws-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(requestMethod).To(Equal(http.MethodGet))
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/workspaces/ws-1/bkmonitor/apms"))
		Expect(apms).To(HaveLen(1))
		Expect(apms[0].ApmID).To(Equal("1001"))
		Expect(apms[0].Name).To(Equal("staging"))
		Expect(apms[0].MetricEnabled).To(BeTrue())
		Expect(apms[0].LogEnabled).To(BeFalse())
		Expect(apms[0].TraceEnabled).To(BeTrue())
		Expect(apms[0].ProfilingEnabled).To(BeFalse())
		Expect(apms[0].AssociatedEnvs).To(HaveLen(1))
		Expect(apms[0].AssociatedEnvs[0].EnvName).To(Equal("staging"))
	})

	It("returns error when listing workspace APMs fails", func() {
		status = http.StatusInternalServerError
		response = `{"error":{"code":"INTERNAL_SERVER_ERROR","message":"internal error"}}`

		_, err := cli.ListWorkspaceApms(context.Background(), "ws-1")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("[500]"))
	})
})
