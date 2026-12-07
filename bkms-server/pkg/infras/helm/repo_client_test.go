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

package helm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
)

var _ = Describe("Helm repo client", func() {
	ctx := context.Background()

	useRepoFetchConfig := func(repoFetch config.HelmRepoFetchConfig) {
		original := config.G
		config.G = &config.Config{Helm: config.HelmConfig{RepoFetch: repoFetch}}
		DeferCleanup(func() { config.G = original })
	}

	// countingServer 转发到 target，并统计收到的请求数，用于确认被拦截的请求没有发出
	countingServer := func(target *httptest.Server) (*httptest.Server, *atomic.Int32) {
		var hits atomic.Int32
		targetURL, _ := url.Parse(target.URL)
		proxy := httputil.NewSingleHostReverseProxy(targetURL)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			proxy.ServeHTTP(w, r)
		}))
		DeferCleanup(srv.Close)
		return srv, &hits
	}

	Describe("ValidateRepoURL", func() {
		BeforeEach(func() {
			useRepoFetchConfig(config.HelmRepoFetchConfig{
				AllowedInternalHosts: []string{"10.1.2.3", "169.254.169.254"},
				DeniedCIDRs:          []string{"203.0.113.0/24"},
			})
		})

		DescribeTable("should reject non-http schemes and disallowed ip literals",
			func(rawURL string) {
				Expect(errors.Is(ValidateRepoURL(rawURL), errAddressNotAllowed)).To(BeTrue())
			},
			Entry("file scheme", "file:///etc/passwd"),
			Entry("loopback ipv4", "http://127.0.0.1:8080/charts"),
			Entry("loopback ipv6", "http://[::1]:8080/charts"),
			Entry("ipv4-mapped loopback", "http://[::ffff:127.0.0.1]/charts"),
			Entry("unspecified", "http://0.0.0.0/charts"),
			Entry("unlisted private RFC1918", "http://10.0.0.1/charts"),
			Entry("configured denied cidr", "https://203.0.113.5/charts"),
			Entry("link-local metadata even if allowlisted", "http://169.254.169.254/latest/meta-data/"),
		)

		DescribeTable("should allow public and allowlisted internal addresses",
			func(rawURL string) {
				Expect(ValidateRepoURL(rawURL)).To(Succeed())
			},
			Entry("public domain", "https://charts.bitnami.com/bitnami"),
			Entry("public ip", "https://1.1.1.1/charts"),
			Entry("allowlisted internal ip", "https://10.1.2.3/charts"),
		)
	})

	Describe("FetchIndex", func() {
		BeforeEach(func() {
			useRepoFetchConfig(config.HelmRepoFetchConfig{AllowedInternalHosts: []string{"127.0.0.1"}})
		})

		It("should not mix up indexes of different repositories under concurrency", func() {
			srvA := testutil.NewHelmRepoServer("chart-a", "chart-a")
			DeferCleanup(srvA.Close)
			srvB := testutil.NewHelmRepoServer("chart-b", "chart-b")
			DeferCleanup(srvB.Close)

			var wg sync.WaitGroup
			for range 10 {
				for repoURL, chartName := range map[string]string{srvA.URL: "chart-a", srvB.URL: "chart-b"} {
					wg.Add(1)
					go func() {
						defer GinkgoRecover()
						defer wg.Done()
						index, err := FetchIndex(ctx, repoURL, "", "")
						Expect(err).NotTo(HaveOccurred())
						Expect(index.Entries).To(HaveLen(1))
						Expect(index.Entries).To(HaveKey(chartName))
					}()
				}
			}
			wg.Wait()
		})

		It("should block hosts resolving to internal ips and redact the error", func() {
			repo := testutil.NewHelmRepoServer("demo", "demo")
			DeferCleanup(repo.Close)
			srv, hits := countingServer(repo)

			// localhost 解析为环回地址，但不在白名单中（白名单只有 127.0.0.1）
			_, err := FetchIndex(ctx, strings.Replace(srv.URL, "127.0.0.1", "localhost", 1), "", "")
			Expect(err).To(HaveOccurred())
			Expect(hits.Load()).To(BeZero())
			Expect(err.Error()).NotTo(ContainSubstring("localhost"))
			Expect(err.Error()).NotTo(ContainSubstring("127.0.0.1"))
		})

		Context("with a self-signed https repository", func() {
			var srv *httptest.Server

			BeforeEach(func() {
				plain := testutil.NewHelmRepoServer("demo", "demo")
				DeferCleanup(plain.Close)
				target, _ := url.Parse(plain.URL)
				srv = httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(target))
				DeferCleanup(srv.Close)
			})

			It("should verify the certificate by default", func() {
				_, err := FetchIndex(ctx, srv.URL, "", "")
				Expect(err).To(HaveOccurred())
			})

			It("should skip verification only for configured hosts", func() {
				useRepoFetchConfig(config.HelmRepoFetchConfig{
					AllowedInternalHosts:       []string{"127.0.0.1"},
					InsecureSkipTLSVerifyHosts: []string{"127.0.0.1"},
				})
				index, err := FetchIndex(ctx, srv.URL, "", "")
				Expect(err).NotTo(HaveOccurred())
				Expect(index.Entries).To(HaveKey("demo"))
			})
		})
	})

	Describe("PullChart", func() {
		BeforeEach(func() {
			useRepoFetchConfig(config.HelmRepoFetchConfig{AllowedInternalHosts: []string{"127.0.0.1"}})
		})

		It("should send basic auth for both index and chart download on the repository host", func() {
			repo := testutil.NewHelmRepoServer("demo", "demo")
			DeferCleanup(repo.Close)
			target, _ := url.Parse(repo.URL)
			proxy := httputil.NewSingleHostReverseProxy(target)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if u, p, ok := r.BasicAuth(); !ok || u != "admin" || p != "secret" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				proxy.ServeHTTP(w, r)
			}))
			DeferCleanup(srv.Close)

			chartDir, err := PullChart(ctx, GinkgoT().TempDir(), srv.URL, "admin", "secret", "demo", "1.0.0")
			Expect(err).NotTo(HaveOccurred())
			Expect(filepath.Base(chartDir)).To(Equal("demo"))
		})

		It("should return ErrChartNotFound for a missing chart version", func() {
			srv := testutil.NewHelmRepoServer("demo", "demo")
			DeferCleanup(srv.Close)

			_, err := PullChart(ctx, GinkgoT().TempDir(), srv.URL, "", "", "demo", "9.9.9")
			Expect(errors.Is(err, ErrChartNotFound)).To(BeTrue())
		})

		It("should block chart urls in index.yaml that point to disallowed hosts", func() {
			chartHost := testutil.NewHelmRepoServer("demo", "demo")
			DeferCleanup(chartHost.Close)
			chartSrv, hits := countingServer(chartHost)
			disallowedChartURL := strings.Replace(chartSrv.URL, "127.0.0.1", "localhost", 1)

			indexSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("apiVersion: v1\nentries:\n  demo:\n  - apiVersion: v2\n    name: demo\n" +
					"    version: 1.0.0\n    urls: [" + disallowedChartURL + "/chart-1.0.0.tgz]\n"))
			}))
			DeferCleanup(indexSrv.Close)

			_, err := PullChart(ctx, GinkgoT().TempDir(), indexSrv.URL, "", "", "demo", "1.0.0")
			Expect(err).To(HaveOccurred())
			Expect(hits.Load()).To(BeZero())
		})

		It("should extract into the Chart.yaml name instead of the repo controlled index key", func() {
			chartName := strings.Repeat("../", 30) + "etc"
			srv := testutil.NewHelmRepoServer(chartName, "evil")
			DeferCleanup(srv.Close)

			dest := GinkgoT().TempDir()
			chartDir, err := PullChart(ctx, dest, srv.URL, "", "", chartName, "1.0.0")
			Expect(err).NotTo(HaveOccurred())
			Expect(chartDir).To(Equal(filepath.Join(dest, "evil")))
			Expect(filepath.Join(chartDir, "Chart.yaml")).To(BeARegularFile())
		})
	})
})
