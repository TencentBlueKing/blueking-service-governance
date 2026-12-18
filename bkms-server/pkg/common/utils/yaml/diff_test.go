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

package yaml_test

import (
	"github.com/MakeNowJust/heredoc"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	yamlutil "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/yaml"
)

var _ = Describe("Diff", func() {
	It("returns an empty list when documents are identical or empty", func() {
		content := heredoc.Doc(`
			replicaCount: 1
			image:
			  tag: "1.20"
		`)
		changes, err := yamlutil.Diff(content, content)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]yamlutil.Change{}))

		changes, err = yamlutil.Diff("", "# comment only")
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]yamlutil.Change{}))
	})

	It("detects added, changed and removed paths with line ranges", func() {
		base := heredoc.Doc(`
			replicaCount: 1
			image:
			  repository: nginx
			  tag: "1.20"
			service:
			  port: 80
		`)
		target := heredoc.Doc(`
			replicaCount: 3
			image:
			  repository: nginx
			  tag: "1.21"
			env: production
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "env", Op: yamlutil.ChangeOpAdded, StartLine: 5, EndLine: 5},
			yamlutil.Change{Path: "image.tag", Op: yamlutil.ChangeOpChanged, StartLine: 4, EndLine: 4},
			yamlutil.Change{Path: "replicaCount", Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 1},
			yamlutil.Change{Path: "service", Op: yamlutil.ChangeOpRemoved},
		))
	})

	It("includes the key line for added or changed block maps and lists", func() {
		base := heredoc.Doc(`
			image: nginx
			ports:
			  - 80
		`)
		target := heredoc.Doc(`
			image:
			  repository: nginx
			  tag: "1.21"
			ports:
			  - 80
			extra:
			  enabled: true
			  items:
			    - a
			    - b
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "image", Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 3},
			yamlutil.Change{Path: "extra", Op: yamlutil.ChangeOpAdded, StartLine: 6, EndLine: 10},
		))
	})

	It("covers all lines of multiline literal and folded scalars", func() {
		base := heredoc.Doc(`
			config: |
			  old line
			note: >
			  old note
			keep: true
		`)
		target := heredoc.Doc(`
			config: |
			  line1

			  line2
			note: >
			  hello
			  world
			keep: true
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "config", Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 4},
			yamlutil.Change{Path: "note", Op: yamlutil.ChangeOpChanged, StartLine: 5, EndLine: 7},
		))
	})

	It("diffs list items by index", func() {
		base := heredoc.Doc(`
			env:
			  - name: A
			    value: "1"
			  - name: B
			    value: "2"
		`)
		target := heredoc.Doc(`
			env:
			  - name: A
			    value: "1"
			  - name: B
			    value: "3"
			  - name: C
			    value: "4"
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "env[1].value", Op: yamlutil.ChangeOpChanged, StartLine: 5, EndLine: 5},
			yamlutil.Change{Path: "env[2]", Op: yamlutil.ChangeOpAdded, StartLine: 6, EndLine: 7},
		))
	})

	It("marks deleted list items as removed without line ranges", func() {
		base := heredoc.Doc(`
			items:
			  - a
			  - b
		`)
		target := heredoc.Doc(`
			items:
			  - a
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]yamlutil.Change{
			{Path: "items[1]", Op: yamlutil.ChangeOpRemoved},
		}))
	})

	It("keeps numeric strings distinct from numbers and handles null values", func() {
		base := heredoc.Doc(`
			tag: "1.20"
			version: "1"
			count: 1
			x: 1
		`)
		target := heredoc.Doc(`
			tag: "1.2"
			version: 1
			count: 1.0
			x: null
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "tag", Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 1},
			yamlutil.Change{Path: "version", Op: yamlutil.ChangeOpChanged, StartLine: 2, EndLine: 2},
			yamlutil.Change{Path: "x", Op: yamlutil.ChangeOpChanged, StartLine: 4, EndLine: 4},
		))
	})

	It("encodes special keys and distinguishes literal dollar key from root", func() {
		base := heredoc.Doc(`
			$: old
			annotations:
			  nginx.ingress.kubernetes.io/rewrite-target: /
		`)
		target := heredoc.Doc(`
			$: new
			annotations:
			  nginx.ingress.kubernetes.io/rewrite-target: /foo
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: `["$"]`, Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 1},
			yamlutil.Change{
				Path:      `annotations["nginx.ingress.kubernetes.io/rewrite-target"]`,
				Op:        yamlutil.ChangeOpChanged,
				StartLine: 3,
				EndLine:   3,
			},
		))
	})

	It("stops block scalar line ranges before unchanged sibling fields in sequence items", func() {
		base := heredoc.Doc(`
			items:
			  - config: |
			      old line
			    name: unchanged
			scripts:
			  - |
			    echo old
			  - echo keep
		`)
		target := heredoc.Doc(`
			items:
			  - config: |
			      line1
			      line2
			    name: unchanged
			scripts:
			  - |
			    echo new1
			    echo new2
			  - echo keep
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			yamlutil.Change{Path: "items[0].config", Op: yamlutil.ChangeOpChanged, StartLine: 2, EndLine: 4},
			yamlutil.Change{Path: "scripts[0]", Op: yamlutil.ChangeOpChanged, StartLine: 7, EndLine: 9},
		))
	})

	It("compares large integers without float64 precision loss", func() {
		base := heredoc.Doc(`
			id: 9007199254740992
		`)
		target := heredoc.Doc(`
			id: 9007199254740993
		`)

		changes, err := yamlutil.Diff(base, target)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]yamlutil.Change{
			{Path: "id", Op: yamlutil.ChangeOpChanged, StartLine: 1, EndLine: 1},
		}))
	})

	It("returns parse errors for invalid YAML", func() {
		_, err := yamlutil.Diff("a: 1", ":\n  -")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("parse target YAML"))
	})
})
