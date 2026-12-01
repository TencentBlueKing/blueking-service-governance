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

	"github.com/coder/websocket"
	"github.com/go-resty/resty/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/version"
)

var _ = Describe("buildWebSocketURL", func() {
	buildURL := func(baseURL, path string, query url.Values) (string, error) {
		cli := &SvcBasedClient{
			cli: resty.New().SetBaseURL(baseURL),
		}
		return cli.buildWebSocketURL(path, query)
	}

	It("converts http scheme to ws", func() {
		result, err := buildURL("http://localhost:8080", "/api/v1/connect", url.Values{"port": {"8080"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("ws://localhost:8080/api/v1/connect?port=8080"))
	})

	It("converts https scheme to wss", func() {
		result, err := buildURL(
			"https://bkms.example.com",
			"/bkms/v1/apps/myapp/envs/test/instances/pod-1/port-forward/connect",
			url.Values{"remotePort": {"80"}, "localPort": {"8080"}},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(
			result,
		).To(Equal("wss://bkms.example.com/bkms/v1/apps/myapp/envs/test/instances/pod-1/port-forward/connect?localPort=8080&remotePort=80"))
	})

	It("preserves base url path prefix", func() {
		result, err := buildURL("http://gateway.example.com/prefix", "/api/connect", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("ws://gateway.example.com/prefix/api/connect"))
	})

	It("preserves ws scheme", func() {
		result, err := buildURL("ws://localhost:9090", "/tunnel", url.Values{"id": {"abc"}})
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("ws://localhost:9090/tunnel?id=abc"))
	})

	It("preserves wss scheme", func() {
		result, err := buildURL("wss://secure.example.com", "/tunnel", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("wss://secure.example.com/tunnel"))
	})

	It("returns error for empty base url", func() {
		_, err := buildURL("", "/api", nil)
		Expect(err).To(HaveOccurred())
	})

	It("returns error for unsupported scheme", func() {
		_, err := buildURL("ftp://example.com", "/api", nil)
		Expect(err).To(HaveOccurred())
	})

	It("handles path with special characters", func() {
		result, err := buildURL(
			"http://localhost:8080",
			"/apps/my%20app/connect",
			url.Values{"key": {"value with spaces"}},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal("ws://localhost:8080/apps/my%20app/connect?key=value+with+spaces"))
	})
})

var _ = Describe("port-forward User-Agent", func() {
	var (
		testServer *httptest.Server
		gotUA      string
		origConfig *config.Config
	)

	BeforeEach(func() {
		origConfig = config.G
		gotUA = ""
		testServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUA = r.Header.Get("User-Agent")
			if r.Header.Get("Upgrade") == "websocket" {
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				_ = conn.CloseNow()
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		}))
		config.G = &config.Config{
			BkmsBaseURL: testServer.URL,
			AccessToken: "test-token",
		}
	})

	AfterEach(func() {
		config.G = origConfig
		testServer.Close()
	})

	It("sends User-Agent on permission precheck", func() {
		cli := New()
		Expect(cli.CheckPortForwardPermission(context.Background(), "app", "env", "inst", 80, 8080)).To(Succeed())
		Expect(gotUA).To(Equal(version.UserAgent()))
	})

	It("sends User-Agent on websocket handshake", func() {
		cli := New().(*SvcBasedClient)
		_, _ = cli.dialWebSocket(context.Background(), "/port-forward", nil)
		Expect(gotUA).To(Equal(version.UserAgent()))
	})
})

var _ = Describe("ExtractServerErrorFromBytes", func() {
	It("appends details to the message", func() {
		body := `{"error":{"code":"INTERNAL_ERROR","message":"internal error",` +
			`"details":[{"code":"","message":"connect target pod: dial tcp: i/o timeout"}]}}`
		Expect(ExtractServerErrorFromBytes([]byte(body))).
			To(Equal("internal error (details: connect target pod: dial tcp: i/o timeout)"))
	})

	It("returns the message only when there are no details", func() {
		body := `{"error":{"code":"INVALID_REQUEST","message":"port-forward is not allowed in production environment","details":[]}}`
		Expect(ExtractServerErrorFromBytes([]byte(body))).
			To(Equal("port-forward is not allowed in production environment"))
	})

	It("returns the raw body when it is not a bkms error", func() {
		Expect(ExtractServerErrorFromBytes([]byte(" bad gateway \n"))).To(Equal("bad gateway"))
		Expect(ExtractServerErrorFromBytes(nil)).To(Equal("server error"))
	})
})

var _ = Describe("port-forward server error", func() {
	var (
		testServer *httptest.Server
		origConfig *config.Config
	)

	BeforeEach(func() {
		origConfig = config.G
		testServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Trace-Id", "trace-1")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"NO_PERMISSION","message":"no permission",` +
				`"details":[{"message":"env not in whitelist"}]}}`))
		}))
		config.G = &config.Config{BkmsBaseURL: testServer.URL, AccessToken: "test-token"}
	})

	AfterEach(func() {
		config.G = origConfig
		testServer.Close()
	})

	It("includes details and trace id on permission precheck", func() {
		err := New().CheckPortForwardPermission(context.Background(), "app", "env", "inst", 80, 8080)
		Expect(err).To(MatchError(
			"port-forward permission denied: no permission (details: env not in whitelist) (trace_id: trace-1)",
		))
	})

	It("includes details and trace id on websocket handshake", func() {
		_, err := New().(*SvcBasedClient).dialWebSocket(context.Background(), "/port-forward", nil)
		Expect(err).To(MatchError(
			"no permission (details: env not in whitelist) (HTTP 403 Forbidden) (trace_id: trace-1)",
		))
	})
})
