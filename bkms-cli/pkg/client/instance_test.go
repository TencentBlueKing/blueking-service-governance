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
	"net/url"
	"time"

	"github.com/go-resty/resty/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/config"
)

var _ = Describe("Instance APIs", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var requestPath string
	var requestQuery url.Values

	BeforeEach(func() {
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestPath, requestQuery = r.URL.Path, r.URL.Query()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"count":"0","results":[]}}`))
		}))
		cli = &SvcBasedClient{cli: resty.New().SetBaseURL(server.URL)}
	})
	AfterEach(func() { server.Close() })

	It("sends pagination without IP filters by default", func() {
		_, err := cli.ListAppInstances(context.Background(), "app-1", "test", ListAppInstancesOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(requestPath).To(Equal("/bkms/v1/bkms-server/apps/app-1/envs/test/instances"))
		Expect(requestQuery.Get("page")).To(Equal("1"))
		Expect(requestQuery.Get("pageSize")).To(Equal("100"))
		Expect(requestQuery).NotTo(HaveKey("podIP"))
		Expect(requestQuery).NotTo(HaveKey("nodeIP"))
	})

	It("sends each IP filter value as a repeated query param", func() {
		_, err := cli.ListAppInstances(context.Background(), "app-1", "test", ListAppInstancesOptions{
			Page:    2,
			PodIPs:  []string{"10.0.0.1", "10.0.0.2"},
			NodeIPs: []string{"192.168.0.1"},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(requestQuery.Get("page")).To(Equal("2"))
		Expect(requestQuery["podIP"]).To(Equal([]string{"10.0.0.1", "10.0.0.2"}))
		Expect(requestQuery["nodeIP"]).To(Equal([]string{"192.168.0.1"}))
	})
})

var _ = Describe("Instance log and event APIs", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var requestPath string
	var requestQuery url.Values
	var responseBody string
	var responseStatus int
	var responseHeader http.Header

	BeforeEach(func() {
		responseBody = `{"data":{"count":"0","results":[]}}`
		responseStatus = http.StatusOK
		responseHeader = http.Header{}
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestPath, requestQuery = r.URL.Path, r.URL.Query()
			for key, values := range responseHeader {
				for _, value := range values {
					w.Header().Add(key, value)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(responseStatus)
			_, _ = w.Write([]byte(responseBody))
		}))
		cli = &SvcBasedClient{
			cli:         resty.New().SetBaseURL(server.URL),
			downloadCli: resty.New().SetBaseURL(server.URL),
			eventsCli:   resty.New().SetBaseURL(server.URL),
		}
	})
	AfterEach(func() { server.Close() })

	Describe("ListAppInstanceLogs", func() {
		It("sends previous and tailLines query params", func() {
			responseBody = `{"data":[{"timestamp":"t1","content":"hello"}]}`
			entries, err := cli.ListAppInstanceLogs(
				context.Background(), "app-1", "test", "pod-1",
				ListAppInstanceLogsOptions{Previous: true, TailLines: 100},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(entries).To(Equal([]LogEntry{{Timestamp: "t1", Content: "hello"}}))
			Expect(requestPath).To(
				Equal("/bkms/v1/bkms-server/apps/app-1/envs/test/instances/pod-1/logs"),
			)
			Expect(requestQuery.Get("previous")).To(Equal("true"))
			Expect(requestQuery.Get("tailLines")).To(Equal("100"))
		})

		It("returns an error on non-200 responses", func() {
			responseStatus = http.StatusNotFound
			_, err := cli.ListAppInstanceLogs(
				context.Background(), "app-1", "test", "pod-1",
				ListAppInstanceLogsOptions{TailLines: 100},
			)
			Expect(err).To(HaveOccurred())
		})
	})

	Describe("DownloadAppInstanceLogs", func() {
		It("reads the body and parses the attachment filename", func() {
			responseBody = "2026-01-01T00:00:00Z line1\n"
			responseHeader.Set("Content-Disposition", `attachment; filename="pod-1_main_20260101.log"`)
			result, err := cli.DownloadAppInstanceLogs(
				context.Background(), "app-1", "test", "pod-1",
				DownloadAppInstanceLogsOptions{Previous: true},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Filename).To(Equal("pod-1_main_20260101.log"))
			Expect(requestPath).To(
				Equal("/bkms/v1/bkms-server/apps/app-1/envs/test/instances/pod-1/logs/download"),
			)
			Expect(requestQuery.Get("previous")).To(Equal("true"))
			Expect(string(result.Content)).To(Equal("2026-01-01T00:00:00Z line1\n"))
		})

		It("falls back to instanceID.log without Content-Disposition", func() {
			result, err := cli.DownloadAppInstanceLogs(
				context.Background(), "app-1", "test", "pod-1",
				DownloadAppInstanceLogsOptions{},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Filename).To(Equal("pod-1.log"))
		})
	})

	Describe("ListEvents", func() {
		It("sends instanceID repeated params and pagination", func() {
			responseBody = `{"data":{"count":"1","results":[{"resourcesName":"pod-1"}]}}`
			result, err := cli.ListEvents(context.Background(), "app-1", "test", ListEventsOptions{
				InstanceIDs: []string{"pod-1", "pod-2"},
				Level:       "Warning",
				Page:        2,
				PageSize:    10,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Total).To(Equal(int64(1)))
			Expect(result.Events).To(HaveLen(1))
			Expect(requestPath).To(Equal("/bkms/v1/bkms-server/apps/app-1/envs/test/events"))
			Expect(requestQuery["instanceID"]).To(Equal([]string{"pod-1", "pod-2"}))
			Expect(requestQuery.Get("level")).To(Equal("Warning"))
			Expect(requestQuery.Get("page")).To(Equal("2"))
			Expect(requestQuery.Get("pageSize")).To(Equal("10"))
		})

		It("defaults pagination and omits empty filters", func() {
			_, err := cli.ListEvents(context.Background(), "app-1", "test", ListEventsOptions{})
			Expect(err).NotTo(HaveOccurred())
			Expect(requestQuery.Get("page")).To(Equal("1"))
			Expect(requestQuery.Get("pageSize")).To(Equal("100"))
			Expect(requestQuery).NotTo(HaveKey("instanceID"))
			Expect(requestQuery).NotTo(HaveKey("level"))
		})

		It("returns the context error when the caller cancels the request", func() {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			_, err := cli.ListEvents(ctx, "app-1", "test", ListEventsOptions{})

			Expect(errors.Is(err, context.Canceled)).To(BeTrue())
		})

		It("configures a dedicated events client with the events timeout", func() {
			// 事件查询必须走独立 client：http.Client.Timeout 无法通过 context 延长。
			// New() 依赖全局配置，聚焦运行该用例时可能尚未初始化，这里显式置空配置。
			prev := config.G
			config.G = &config.Config{}
			DeferCleanup(func() { config.G = prev })

			svc := New().(*SvcBasedClient)
			Expect(svc.eventsCli).NotTo(BeNil())
			Expect(svc.eventsCli.GetClient().Timeout).To(Equal(eventsRequestTimeout))
		})

		It("reports the caller deadline instead of the friendly timeout message", func() {
			slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(100 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			}))
			defer slowServer.Close()
			cli.eventsCli = resty.New().SetBaseURL(slowServer.URL)

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
			defer cancel()

			_, err := cli.ListEvents(ctx, "app-1", "test", ListEventsOptions{})

			Expect(errors.Is(err, context.DeadlineExceeded)).To(BeTrue())
			Expect(err.Error()).NotTo(ContainSubstring("timed out after"))
		})
	})
})

var _ = Describe("isTimeoutError", func() {
	It("detects context deadline exceeded", func() {
		Expect(isTimeoutError(context.DeadlineExceeded)).To(BeTrue())
	})

	It("detects wrapped url errors with timeout", func() {
		err := &url.Error{Op: "Get", URL: "http://example.com", Err: context.DeadlineExceeded}
		Expect(isTimeoutError(err)).To(BeTrue())
	})

	It("rejects other errors", func() {
		Expect(isTimeoutError(errors.New("boom"))).To(BeFalse())
	})
})
