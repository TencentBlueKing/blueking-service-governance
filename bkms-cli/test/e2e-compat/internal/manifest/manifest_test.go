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

package manifest_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/test/e2e-compat/internal/manifest"
)

var _ = Describe("Version", func() {
	It("parses version with or without v prefix", func() {
		v, err := manifest.ParseVersion("v1.0.7")
		Expect(err).NotTo(HaveOccurred())
		Expect(v).To(Equal(manifest.Version{Raw: "1.0.7", Major: 1, Minor: 0, Patch: 7}))
	})

	It("rejects invalid version", func() {
		_, err := manifest.ParseVersion("1.0")
		Expect(err).To(HaveOccurred())
	})

	DescribeTable("AtLeast",
		func(raw string, major, minor, patch int, expected bool) {
			v, err := manifest.ParseVersion(raw)
			Expect(err).NotTo(HaveOccurred())
			Expect(v.AtLeast(major, minor, patch)).To(Equal(expected))
		},
		Entry("equal", "1.0.7", 1, 0, 7, true),
		Entry("higher patch", "1.0.8", 1, 0, 7, true),
		Entry("lower patch", "1.0.6", 1, 0, 7, false),
		Entry("higher minor beats lower patch", "1.1.0", 1, 0, 9, true),
		Entry("lower major", "0.9.9", 1, 0, 0, false),
	)
})

var _ = Describe("Load", func() {
	var dir string

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
	})

	write := func(name, content string) {
		Expect(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600)).To(Succeed())
	}
	load := func(raw string) ([]string, error) {
		v, err := manifest.ParseVersion(raw)
		Expect(err).NotTo(HaveOccurred())
		return manifest.Load(dir, v)
	}

	It("accumulates manifests in version order and ignores comments and duplicates", func() {
		write("v1.0.1.txt", "# comment\napp list\n\napp get\n")
		write("v1.0.10.txt", "app delete\n")
		write("v1.0.2.txt", "app create\napp list\n")

		Expect(load("1.0.1")).To(Equal([]string{"app list", "app get"}))
		Expect(load("1.0.2")).To(Equal([]string{"app list", "app get", "app create"}))
		Expect(load("1.0.10")).To(Equal([]string{"app list", "app get", "app create", "app delete"}))
	})

	It("removes commands marked with '-' from that version on", func() {
		write("v1.0.1.txt", "app list\napp get\n")
		write("v1.0.2.txt", "- app get\napp create\n")
		write("v1.0.3.txt", "app get\n")

		Expect(load("1.0.1")).To(Equal([]string{"app list", "app get"}))
		Expect(load("1.0.2")).To(Equal([]string{"app list", "app create"}))
		Expect(load("1.0.3")).To(Equal([]string{"app list", "app create", "app get"}))
	})

	It("fails when removing a command that does not exist", func() {
		write("v1.0.1.txt", "app list\n")
		write("v1.0.2.txt", "-app get\n")

		_, err := load("1.0.2")
		Expect(err).To(MatchError(ContainSubstring(`v1.0.2.txt removes "app get"`)))
	})

	It("fails when the manifest of the version itself is missing", func() {
		write("v1.0.1.txt", "app list\n")

		_, err := load("1.0.2")
		Expect(err).To(MatchError(ContainSubstring("manifest v1.0.2.txt not found")))
	})
})
