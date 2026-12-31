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

package e2eutil_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/internal/e2eutil"
)

type extendedEnv struct {
	e2eutil.Env

	Port string `env:"E2EUTIL_TEST_PORT" envDefault:"80"`
}

var _ = Describe("e2eutil", func() {
	base := map[string]string{
		"BKMS_API_URL":      "https://bkms.example.com",
		"BKMS_USERNAME":     "tester",
		"BKMS_TOKEN":        "secret-token",
		"BKMS_WORKSPACE_ID": "ws",
		"BKMS_APP_ID":       "app",
		"BKMS_ENV_NAME":     "stag",
	}
	setEnv := func(kv map[string]string) {
		for k, v := range kv {
			GinkgoT().Setenv(k, v)
		}
	}

	Describe("LoadEnv", func() {
		It("parses the embedded Env and extra fields with defaults", func() {
			setEnv(base)
			cfg := new(extendedEnv)
			Expect(e2eutil.LoadEnv(cfg)).To(Succeed())
			Expect(cfg.APIUrl).To(Equal("https://bkms.example.com"))
			Expect(cfg.Token).To(Equal("secret-token"))
			Expect(cfg.EnvName).To(Equal("stag"))
			Expect(cfg.Port).To(Equal("80"))
		})

		It("fails when a required var is empty", func() {
			setEnv(base)
			GinkgoT().Setenv("BKMS_TOKEN", "")
			Expect(e2eutil.LoadEnv(new(extendedEnv))).To(MatchError(ContainSubstring("BKMS_TOKEN")))
		})
	})

	Describe("WriteConfig", func() {
		read := func(path string) map[string]any {
			data, err := os.ReadFile(path)
			Expect(err).NotTo(HaveOccurred())
			out := map[string]any{}
			Expect(yaml.Unmarshal(data, &out)).To(Succeed())
			return out
		}
		e := &e2eutil.Env{
			APIUrl:      "https://bkms.example.com",
			Username:    "tester",
			Token:       "secret-token",
			WorkspaceID: "ws",
		}

		It("writes credentials and default workspace when authenticated", func() {
			path := filepath.Join(GinkgoT().TempDir(), "config.yaml")
			Expect(e2eutil.WriteConfig(path, e, true)).To(Succeed())
			Expect(read(path)).To(Equal(map[string]any{
				"bkmsBaseUrl": "https://bkms.example.com",
				"username":    "tester",
				"accessToken": "secret-token",
				"defaults":    map[string]any{"workspaceID": "ws"},
			}))
		})

		It("writes only the API URL when unauthenticated", func() {
			path := filepath.Join(GinkgoT().TempDir(), "config.yaml")
			Expect(e2eutil.WriteConfig(path, e, false)).To(Succeed())
			Expect(read(path)).To(Equal(map[string]any{"bkmsBaseUrl": "https://bkms.example.com"}))
		})
	})

	Describe("CommandEnv", func() {
		It("overrides an inherited CLI config path", func() {
			GinkgoT().Setenv(e2eutil.ConfigEnvKey, "/inherited.yaml")
			env := e2eutil.CommandEnv("/isolated.yaml", "EXTRA=1")
			Expect(env).NotTo(ContainElement(e2eutil.ConfigEnvKey + "=/inherited.yaml"))
			Expect(env).To(ContainElements(e2eutil.ConfigEnvKey+"=/isolated.yaml", "EXTRA=1"))
		})
	})

	Describe("Login", func() {
		It("masks the token in errors", func() {
			bin := filepath.Join(GinkgoT().TempDir(), "fake-cli")
			Expect(os.WriteFile(bin, []byte("#!/bin/sh\necho login failed\nexit 1\n"), 0o700)).To(Succeed())

			err := e2eutil.Login(bin, "/dev/null", &e2eutil.Env{Token: "secret-token", WorkspaceID: "ws"})
			Expect(err).To(MatchError(ContainSubstring("login --access-token ******")))
			Expect(err.Error()).NotTo(ContainSubstring("secret-token"))
		})
	})
})
