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
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/go-resty/resty/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
)

// 以下响应体取自 bkms-server 真实接口返回（serializer.AppSpecProbeOutput / AppSpecLifecycleOutput），
// 用于防止 CLI 结构体的 json tag、嵌套结构与服务端再次漂移。
const (
	probeEffectiveResp = `{"data":{
		"liveness":{
			"probeHandler":{"type":"HTTP","command":[],"url":"/healthz","headers":{},"port":18090,"shCommand":""},
			"initialDelaySeconds":20,"timeoutSeconds":3,"periodSeconds":10,"successThreshold":0,"failureThreshold":3
		},
		"readiness":{
			"probeHandler":{"type":"EXEC","command":["/bin/sh","-c","cat /tmp/ready"],"url":"","headers":{},"port":0,"shCommand":""},
			"initialDelaySeconds":10,"timeoutSeconds":3,"periodSeconds":5,"successThreshold":1,"failureThreshold":3
		},
		"startup":null
	}}`

	lifecycleEffectiveResp = `{"data":{
		"postStart":{
			"type":"HTTP",
			"exec":null,
			"http":{"url":"http://127.0.0.1:8080/warmup","headers":{"X-From":"bkms"}}
		},
		"preStop":{
			"type":"EXEC",
			"exec":{"command":[],"shCommand":"echo draining realtime-push","sleepSeconds":"10"},
			"http":null
		},
		"terminationGracePeriodSeconds":"45"
	}}`
)

var _ = Describe("AppSpec section APIs", func() {
	var cli *SvcBasedClient
	var server *httptest.Server
	var response string

	BeforeEach(func() {
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(response))
		}))
		cli = &SvcBasedClient{cli: resty.New().SetBaseURL(server.URL)}
	})
	AfterEach(func() { server.Close() })

	It("decodes probe handler type and fields from server response", func() {
		response = probeEffectiveResp
		var result ProbeConfig
		Expect(cli.GetAppSpecEnvEffectiveSection(
			context.Background(), "app-1", "staging", AppSpecSectionProbe, &result,
		)).To(Succeed())

		Expect(result.Liveness).NotTo(BeNil())
		Expect(result.Liveness.Handler).NotTo(BeNil())
		Expect(result.Liveness.Handler.Type).To(Equal("HTTP"))
		Expect(result.Liveness.Handler.URL).To(Equal("/healthz"))
		Expect(result.Liveness.Handler.Port).To(Equal(int32(18090)))
		Expect(result.Liveness.InitialDelaySeconds).To(Equal(lo.ToPtr(int32(20))))

		Expect(result.Readiness.Handler.Type).To(Equal("EXEC"))
		Expect(result.Readiness.Handler.Command).To(Equal([]string{"/bin/sh", "-c", "cat /tmp/ready"}))
		Expect(result.Startup).To(BeNil())

		// 再次序列化时必须输出 type，而不是 bson 字段名 _type
		out, err := json.Marshal(result)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(out)).To(ContainSubstring(`"type":"HTTP"`))
		Expect(string(out)).NotTo(ContainSubstring(`_type`))
	})

	It("decodes nested lifecycle handlers from server response", func() {
		response = lifecycleEffectiveResp
		var result LifecycleConfig
		Expect(cli.GetAppSpecEnvEffectiveSection(
			context.Background(), "app-1", "staging", AppSpecSectionLifecycle, &result,
		)).To(Succeed())

		Expect(result.TerminationGracePeriodSeconds).To(Equal(lo.ToPtr("45")))

		Expect(result.PreStop).NotTo(BeNil())
		Expect(result.PreStop.Type).To(Equal("EXEC"))
		Expect(result.PreStop.Exec).NotTo(BeNil())
		Expect(result.PreStop.Exec.ShCommand).To(Equal("echo draining realtime-push"))
		Expect(result.PreStop.Exec.SleepSeconds).To(Equal(lo.ToPtr("10")))
		Expect(result.PreStop.HTTP).To(BeNil())

		Expect(result.PostStart).NotTo(BeNil())
		Expect(result.PostStart.Type).To(Equal("HTTP"))
		Expect(result.PostStart.HTTP).NotTo(BeNil())
		Expect(result.PostStart.HTTP.URL).To(Equal("http://127.0.0.1:8080/warmup"))
		Expect(result.PostStart.HTTP.Headers).To(HaveKeyWithValue("X-From", "bkms"))
	})

	DescribeTable("covers every field of the server response",
		func(resp string, target any) {
			// 严格模式解码：服务端返回而 CLI 结构体未声明的字段会直接报错，
			// 用于发现字段改名（如 type/_type）或结构变化（如扁平/嵌套）导致的静默丢数据。
			var wrapper struct {
				Data json.RawMessage `json:"data"`
			}
			Expect(json.Unmarshal([]byte(resp), &wrapper)).To(Succeed())
			dec := json.NewDecoder(bytes.NewReader(wrapper.Data))
			dec.DisallowUnknownFields()
			Expect(dec.Decode(target)).To(Succeed())
		},
		Entry("probe", probeEffectiveResp, &ProbeConfig{}),
		Entry("lifecycle", lifecycleEffectiveResp, &LifecycleConfig{}),
	)
})
