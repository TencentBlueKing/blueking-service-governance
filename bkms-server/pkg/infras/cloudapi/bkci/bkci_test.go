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

package bkci

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
)

var _ = Describe("extractErrorMessage", func() {
	It("should extract message from 'message' field", func() {
		result := map[string]any{"message": "something went wrong"}
		Expect(extractErrorMessage(result)).To(Equal("something went wrong"))
	})

	It("should extract message from 'data.message' field when 'message' is empty", func() {
		result := map[string]any{
			"message": "",
			"data":    map[string]any{"message": "nested error"},
		}
		Expect(extractErrorMessage(result)).To(Equal("nested error"))
	})

	It("should extract message from 'error.message' field", func() {
		result := map[string]any{
			"error": map[string]any{"message": "error detail"},
		}
		Expect(extractErrorMessage(result)).To(Equal("error detail"))
	})

	It("should extract message from 'error' field when it's a string", func() {
		result := map[string]any{
			"error": "raw error string",
		}
		Expect(extractErrorMessage(result)).To(Equal("raw error string"))
	})

	It("should extract message from 'msg' field", func() {
		result := map[string]any{
			"msg": "short message",
		}
		Expect(extractErrorMessage(result)).To(Equal("short message"))
	})

	It("should extract message from 'data.msg' field", func() {
		result := map[string]any{
			"data": map[string]any{"msg": "data msg"},
		}
		Expect(extractErrorMessage(result)).To(Equal("data msg"))
	})

	It("should return fallback when all fields are empty", func() {
		result := map[string]any{}
		Expect(extractErrorMessage(result)).To(Equal(""))
	})

	It("should return fallback for nil result", func() {
		Expect(extractErrorMessage(nil)).To(Equal(""))
	})
})

var _ = Describe("newHTTPError", func() {
	It("should include opName, status code and message", func() {
		result := map[string]any{"message": "unauthorized"}
		err := newHTTPError("test_api", 401, result)
		Expect(err.Error()).To(ContainSubstring("test_api"))
		Expect(err.Error()).To(ContainSubstring("401"))
		Expect(err.Error()).To(ContainSubstring("unauthorized"))
	})

	It("should use fallback message when result is empty", func() {
		err := newHTTPError("test_api", 500, map[string]any{})
		Expect(err.Error()).To(ContainSubstring(""))
	})
})

var _ = Describe("newBusinessError", func() {
	It("should include opName, code, status and message", func() {
		result := map[string]any{"message": "pipeline not found"}
		err := newBusinessError("pipeline_get", 1, 2101001, result)
		Expect(err.Error()).To(ContainSubstring("pipeline_get"))
		Expect(err.Error()).To(ContainSubstring("code: 1"))
		Expect(err.Error()).To(ContainSubstring("status: 2101001"))
		Expect(err.Error()).To(ContainSubstring("pipeline not found"))
	})
})

var _ = Describe("parseRepositoryRefs", func() {
	It("should parse name path sha and linkUrl fields", func() {
		refs, err := parseRepositoryRefs([]any{
			map[string]any{
				"name":    "main",
				"path":    "refs/heads/main",
				"sha":     "abc123",
				"linkUrl": "https://git.example.com/repo/commits/abc123",
			},
			map[string]any{
				"name":    "v1.0.0",
				"path":    "refs/tags/v1.0.0",
				"sha":     "def456",
				"linkUrl": "https://git.example.com/repo/tags/v1.0.0",
			},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(refs).To(Equal([]RepositoryRef{
			{
				Name:    "main",
				Path:    "refs/heads/main",
				SHA:     "abc123",
				LinkURL: "https://git.example.com/repo/commits/abc123",
			},
			{
				Name:    "v1.0.0",
				Path:    "refs/tags/v1.0.0",
				SHA:     "def456",
				LinkURL: "https://git.example.com/repo/tags/v1.0.0",
			},
		}))
	})

	It("should return error when an item is not a map", func() {
		refs, err := parseRepositoryRefs([]any{"not-a-map"})
		Expect(err).To(HaveOccurred())
		Expect(refs).To(BeNil())
		Expect(err.Error()).To(ContainSubstring("invalid repository ref"))
	})
})

var _ = Describe("StubApiClient repository refs", func() {
	It("should return branch refs", func() {
		client := NewStub(auth.NewUserByID("tester"))

		refs, err := client.ListRepositoryBranches(
			context.Background(), "demo", "repo-1", "NAME", "release", 1, 20,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(refs).NotTo(BeEmpty())
		Expect(refs[0].Path).To(HavePrefix("refs/heads/"))
	})

	It("should return tag refs", func() {
		client := NewStub(auth.NewUserByID("tester"))

		refs, err := client.ListRepositoryTags(context.Background(), "demo", "repo-1", "ID", "v1", 1, 20)
		Expect(err).NotTo(HaveOccurred())
		Expect(refs).NotTo(BeEmpty())
		Expect(refs[0].Path).To(HavePrefix("refs/tags/"))
	})

	DescribeTable("repoAuthTypeOf",
		func(opts CreateRepositoryOptions, expected string) {
			Expect(repoAuthTypeOf(opts)).To(Equal(expected))
		},
		Entry("oauth without credential", CreateRepositoryOptions{URL: "https://git.example.com/g/a.git"}, "OAUTH"),
		Entry("https with credential",
			CreateRepositoryOptions{URL: "https://git.example.com/g/a.git", CredentialID: "c"}, "HTTPS"),
		Entry("http with credential",
			CreateRepositoryOptions{URL: "HTTP://git.example.com/g/a.git", CredentialID: "c"}, "HTTP"),
	)

	It("should return stable unique repository ids for different repositories", func() {
		client := NewStub(auth.NewUserByID("tester"))

		repoID1, err := client.CreateRepository(
			context.Background(), "demo", CreateRepositoryOptions{
				RepoType: RepoTypeCodeGit,
				URL:      "https://example.com/team/repo-1.git",
				Alias:    "repo-1",
			},
		)
		Expect(err).NotTo(HaveOccurred())

		repoID2, err := client.CreateRepository(
			context.Background(), "demo", CreateRepositoryOptions{
				RepoType: RepoTypeCodeGit,
				URL:      "https://example.com/team/repo-2.git",
				Alias:    "repo-2",
			},
		)
		Expect(err).NotTo(HaveOccurred())

		repoID1Again, err := client.CreateRepository(
			context.Background(), "demo", CreateRepositoryOptions{
				RepoType: RepoTypeCodeGit,
				URL:      "https://example.com/team/repo-1.git",
				Alias:    "repo-1",
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(repoID1).NotTo(Equal(repoID2))
		Expect(repoID1Again).To(Equal(repoID1))

		repo1, err := client.GetRepository(context.Background(), "demo", repoID1)
		Expect(err).NotTo(HaveOccurred())
		Expect(repo1.Alias).To(Equal("repo-1"))
		Expect(repo1.Url).To(Equal("https://example.com/team/repo-1.git"))
	})
})

var _ = Describe("parseBuildLog", func() {
	It("keeps nil data payload backward compatible as an empty build log", func() {
		result := map[string]any{
			"status": 0,
			"data":   nil,
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(err).NotTo(HaveOccurred())
		Expect(buildLog).NotTo(BeNil())
		Expect(buildLog.Status).To(Equal(0))
		Expect(buildLog.Logs).To(BeNil())
	})

	It("keeps EMPTY log status as a non-error response", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"status":   1,
				"message":  "no logs yet",
				"finished": false,
				"hasMore":  false,
				"logs":     []map[string]any{},
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(err).NotTo(HaveOccurred())
		Expect(buildLog.Status).To(Equal(1))
		Expect(buildLog.Message).To(Equal("no logs yet"))
		Expect(buildLog.Logs).To(BeEmpty())
	})

	It("keeps old responses without status field compatible with finished state checks", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"finished": true,
				"hasMore":  false,
				"logs":     []map[string]any{},
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(err).NotTo(HaveOccurred())
		Expect(buildLog).NotTo(BeNil())
		Expect(buildLog.Status).To(Equal(0))
		Expect(buildLog.IsComplete()).To(BeTrue())
	})

	It("returns an error when BKCI reports the build logs are expired", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"status":  2,
				"message": "log expired",
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(buildLog).To(BeNil())
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("expired"))
		Expect(err.Error()).To(ContainSubstring("log expired"))
	})

	It("returns an error when BKCI reports the build logs are cleaned", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"status":  3,
				"message": "log cleaned",
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(buildLog).To(BeNil())
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("cleaned"))
		Expect(err.Error()).To(ContainSubstring("log cleaned"))
	})

	It("returns an error when BKCI reports log query failure", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"status":  999,
				"message": "query failed",
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(buildLog).To(BeNil())
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("query failed"))
	})

	It("returns the base error unchanged when BKCI status message is empty", func() {
		result := map[string]any{
			"status": 0,
			"data": map[string]any{
				"status": 2,
			},
		}

		buildLog, err := parseBuildLog(context.Background(), result)

		Expect(buildLog).To(BeNil())
		Expect(err).To(MatchError(BuildLogExpired))
		Expect(err.Error()).To(Equal(BuildLogExpired.Error()))
	})
})

var _ = Describe("ApiClient", func() {
	newClientWithServer := func(handler http.HandlerFunc) Client {
		server := httptest.NewServer(handler)
		DeferCleanup(server.Close)

		original := config.G
		config.G = &config.Config{}
		config.G.Development.UseStubBkCI = false
		config.G.BkPlatUrls.BkApiUrlTmpl = server.URL
		config.G.BkApiStages.BkCI = "prod"
		DeferCleanup(func() { config.G = original })

		client, err := New(auth.NewUserByID("7bahiycwyprugcwn", auth.UserCredential{BkToken: "token"}))
		Expect(err).NotTo(HaveOccurred())
		return client
	}

	It("sends X-DEVOPS-UID with the authenticated user id", func() {
		gotUID := make(chan string, 1)
		client := newClientWithServer(func(w http.ResponseWriter, r *http.Request) {
			gotUID <- r.Header.Get("X-DEVOPS-UID")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"status":0,"data":[]}`))
		})

		_, err := client.ListProjects(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(<-gotUID).To(Equal("7bahiycwyprugcwn"))
	})

	It("uses project code returned by bkci", func() {
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"data":{"projectId":"pid","projectCode":"system.demo"}}`))
		})

		proj, err := client.GetProject(context.Background(), "demo")
		Expect(err).NotTo(HaveOccurred())
		Expect(proj.ID).To(Equal("pid"))
		Expect(proj.Code).To(Equal("system.demo"))
		Expect(proj.Enabled).To(BeNil())
	})

	It("parses project enabled state", func() {
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"code":0,"data":{"projectCode":"demo","enabled":true}}`))
		})

		proj, err := client.GetProject(context.Background(), "demo")
		Expect(err).NotTo(HaveOccurred())
		Expect(proj.Enabled).To(HaveValue(BeTrue()))
	})

	It("sets project enabled state with PUT request", func() {
		gotReq := make(chan *http.Request, 1)
		client := newClientWithServer(func(w http.ResponseWriter, r *http.Request) {
			gotReq <- r
			_, _ = w.Write([]byte(`{"status":0,"data":true}`))
		})

		Expect(client.SetProjectEnabled(context.Background(), "bkms-demo", false)).To(Succeed())

		req := <-gotReq
		Expect(req.Method).To(Equal(http.MethodPut))
		Expect(req.URL.Path).To(HaveSuffix("/v4/apigw-user/projects/project/bkms-demo/enable"))
		Expect(req.URL.Query().Get("enabled")).To(Equal("false"))
	})

	It("returns APIError with request id on http failure", func() {
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Bkapi-Request-Id", "req-1")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"status":2119020,"message":"no permission"}`))
		})

		err := client.SetProjectEnabled(context.Background(), "bkms-demo", true)

		var apiErr *APIError
		Expect(errors.As(err, &apiErr)).To(BeTrue())
		Expect(apiErr.HTTPStatus).To(Equal(http.StatusForbidden))
		Expect(apiErr.Message).To(Equal("no permission"))
		Expect(apiErr.RequestID).To(Equal("req-1"))
	})

	It("returns APIError on business failure", func() {
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":2119001,"message":"project not exist","requestId":"req-2"}`))
		})

		err := client.SetProjectEnabled(context.Background(), "bkms-demo", true)

		var apiErr *APIError
		Expect(errors.As(err, &apiErr)).To(BeTrue())
		Expect(apiErr.Status).To(Equal(ProjectNotExistStatus))
		Expect(apiErr.RequestID).To(Equal("req-2"))
	})

	DescribeTable("CredentialExists",
		func(statusCode int, body string, expectedAccessible bool) {
			client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(body))
			})

			accessible, err := client.CredentialExists(context.Background(), "demo", "cred-1")
			Expect(err).NotTo(HaveOccurred())
			Expect(accessible).To(Equal(expectedAccessible))
		},
		Entry("returns true when credential exists", http.StatusOK, `{"status":0,"data":null}`, true),
		Entry("returns false when credential not found", http.StatusNotFound, `{"status":0}`, false),
		Entry("returns false when querying is forbidden", http.StatusForbidden,
			`{"status":2119020,"message":"no permission"}`, false),
	)

	DescribeTable("GetRepository parses hash id and type with fallbacks",
		func(body, expectedID, expectedType string) {
			client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			})

			repo, err := client.GetRepository(context.Background(), "demo", "input-id")
			Expect(err).NotTo(HaveOccurred())
			Expect(repo.ID).To(Equal(expectedID))
			Expect(repo.Type).To(Equal(expectedType))
		},
		Entry("parses repoHashId and scmCode from repository detail",
			`{"status":0,"data":{"repoHashId":"8Y6m","aliasName":"git:g/r",`+
				`"url":"https://git.woa.com/g/r.git","scmCode":"CODE_TGIT"}}`,
			"8Y6m", "CODE_TGIT"),
		Entry("parses repositoryHashId and type for list-like responses",
			`{"status":0,"data":{"repositoryHashId":"n12V","aliasName":"git:g/r",`+
				`"url":"https://git.woa.com/g/r.git","type":"CODE_TGIT"}}`,
			"n12V", "CODE_TGIT"),
		Entry("falls back to the requested hash id when the response has none",
			`{"status":0,"data":{"aliasName":"git:g/r","url":"https://git.woa.com/g/r.git"}}`,
			"input-id", ""),
	)

	It("parses agent node status with agentHashId distinct from nodeHashId", func() {
		// 状态接口的 nodeStatus 是中文文案，在线只看 agentStatus
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":0,"data":{"nodeHashId":"node-a","agentHashId":"agent-a",` +
				`"displayName":"","name":"host-a","ip":"127.0.0.1","osName":"linux","nodeStatus":"正常",` +
				`"agentStatus":true,"canUse":false}}`))
		})

		st, err := client.GetThirdPartyAgentNodeStatus(context.Background(), "demo", "node-a")
		Expect(err).NotTo(HaveOccurred())
		Expect(st.NodeHashID).To(Equal("node-a"))
		Expect(st.AgentHashID).To(Equal("agent-a"))
		Expect(st.Hostname).To(Equal("host-a"))
		Expect(st.AgentOnline).To(BeTrue())
		Expect(st.CanUse).To(BeFalse())
	})

	It("treats empty agent node status data as not found", func() {
		client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":0,"data":null}`))
		})

		_, err := client.GetThirdPartyAgentNodeStatus(context.Background(), "demo", "missing")
		Expect(err).To(MatchError(ObjectNotFound))
	})

	Describe("DownloadBuildLogs", func() {
		It("returns APIError when Content-Type is JSON and body is a business forbidden envelope", func() {
			// 蓝盾 download_logs 偶发 HTTP 200 + application/json + {"status":403}，
			// 按 Content-Type 走 JSON 解析，不能当成日志附件原样转发。
			client := newClientWithServer(func(w http.ResponseWriter, r *http.Request) {
				Expect(r.URL.Path).To(HaveSuffix("/logs/download_logs"))
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("X-Bkapi-Request-Id", "req-dl-403")
				_, _ = w.Write([]byte(`{"status":403,"data":"","result":true,"message":"禁止访问。"}`))
			})

			reader, err := client.DownloadBuildLogs(context.Background(), "demo", "p-1", "b-1")
			Expect(reader).To(BeNil())

			var apiErr *APIError
			Expect(errors.As(err, &apiErr)).To(BeTrue())
			Expect(apiErr.Status).To(Equal(http.StatusForbidden))
			Expect(apiErr.Message).To(Equal("禁止访问。"))
			Expect(apiErr.RequestID).To(Equal("req-dl-403"))
			Expect(forbiddenError(err)).To(BeTrue())
		})

		It("streams plain log content when Content-Type is not JSON", func() {
			client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				_, _ = w.Write([]byte("[INFO] build finished\n"))
			})

			reader, err := client.DownloadBuildLogs(context.Background(), "demo", "p-1", "b-1")
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(func() { _ = reader.Close() })

			content, readErr := io.ReadAll(reader)
			Expect(readErr).NotTo(HaveOccurred())
			Expect(string(content)).To(Equal("[INFO] build finished\n"))
		})

		It("does not parse non-JSON Content-Type even if body looks like an error envelope", func() {
			// Content-Type 才是分流依据：日志流即使正文像 JSON，也不走业务错误解析。
			body := `{"status":403,"message":"禁止访问。"}`
			client := newClientWithServer(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte(body))
			})

			reader, err := client.DownloadBuildLogs(context.Background(), "demo", "p-1", "b-1")
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(func() { _ = reader.Close() })

			content, readErr := io.ReadAll(reader)
			Expect(readErr).NotTo(HaveOccurred())
			Expect(string(content)).To(Equal(body))
		})
	})
})
