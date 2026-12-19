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

package appcfg

import (
	"github.com/MakeNowJust/heredoc"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("DiffYAMLContent", func() {
	It("returns an empty list when overlay produces no differences", func() {
		content := heredoc.Doc(`
			replicaCount: 1
			image:
			  tag: "1.20"
		`)
		changes, err := DiffYAMLContent(content, content)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]OverlayChange{}))
	})

	It("returns an empty list when both documents are empty", func() {
		changes, err := DiffYAMLContent("", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]OverlayChange{}))
	})

	It("detects added, changed and removed paths with compiled line ranges", func() {
		base := heredoc.Doc(`
			replicaCount: 1
			image:
			  repository: nginx
			  tag: "1.20"
			service:
			  port: 80
		`)
		compiled := heredoc.Doc(`
			replicaCount: 3
			image:
			  repository: nginx
			  tag: "1.21"
			env: production
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			OverlayChange{Path: "env", Op: OverlayChangeOpAdded, StartLine: 5, EndLine: 5},
			OverlayChange{Path: "image.tag", Op: OverlayChangeOpChanged, StartLine: 4, EndLine: 4},
			OverlayChange{Path: "replicaCount", Op: OverlayChangeOpChanged, StartLine: 1, EndLine: 1},
			OverlayChange{Path: "service", Op: OverlayChangeOpRemoved},
		))
	})

	It("diffs nested maps introduced by overlay merge", func() {
		base := heredoc.Doc(`
			global:
			  image: myapp:v1.0
			  replicas: 3
			service:
			  port: 8080
		`)
		overlay := heredoc.Doc(`
			global:
			  image: myapp:v2.0
			  env: production
		`)
		compiled, err := mergeYAMLContent(base, &overlay, MergeStrategyStrategicMerge)
		Expect(err).NotTo(HaveOccurred())

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())

		Expect(changes).To(HaveLen(2))
		byPath := map[string]OverlayChange{}
		for _, change := range changes {
			byPath[change.Path] = change
		}
		Expect(byPath).To(HaveKey("global.env"))
		Expect(byPath["global.env"].Op).To(Equal(OverlayChangeOpAdded))
		Expect(byPath["global.env"].StartLine).To(BeNumerically(">", 0))
		Expect(byPath).To(HaveKey("global.image"))
		Expect(byPath["global.image"].Op).To(Equal(OverlayChangeOpChanged))
		Expect(byPath["global.image"].StartLine).To(BeNumerically(">", 0))
	})

	It("diffs list items by index", func() {
		base := heredoc.Doc(`
			env:
			  - name: A
			    value: "1"
			  - name: B
			    value: "2"
		`)
		compiled := heredoc.Doc(`
			env:
			  - name: A
			    value: "1"
			  - name: B
			    value: "3"
			  - name: C
			    value: "4"
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			OverlayChange{Path: "env[1].value", Op: OverlayChangeOpChanged, StartLine: 5, EndLine: 5},
			OverlayChange{Path: "env[2]", Op: OverlayChangeOpAdded, StartLine: 6, EndLine: 7},
		))
	})

	It("marks deleted list items as removed without compiled line ranges", func() {
		base := heredoc.Doc(`
			items:
			  - a
			  - b
		`)
		compiled := heredoc.Doc(`
			items:
			  - a
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]OverlayChange{
			{Path: "items[1]", Op: OverlayChangeOpRemoved},
		}))
	})

	It("keeps numeric-looking strings distinct from each other and from numbers", func() {
		base := heredoc.Doc(`
			tag: "1.20"
			version: "1"
			count: 1
		`)
		compiled := heredoc.Doc(`
			tag: "1.2"
			version: 1
			count: 1
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(ConsistOf(
			OverlayChange{Path: "tag", Op: OverlayChangeOpChanged, StartLine: 1, EndLine: 1},
			OverlayChange{Path: "version", Op: OverlayChangeOpChanged, StartLine: 2, EndLine: 2},
		))
	})

	It("treats null value changes as changed with line ranges", func() {
		base := heredoc.Doc(`
			x: 1
			y: keep
		`)
		compiled := heredoc.Doc(`
			x: null
			y: keep
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]OverlayChange{
			{Path: "x", Op: OverlayChangeOpChanged, StartLine: 1, EndLine: 1},
		}))
	})

	It("encodes dotted annotation keys and still locates line ranges", func() {
		base := heredoc.Doc(`
			annotations:
			  nginx.ingress.kubernetes.io/rewrite-target: /
			  app.kubernetes.io/name: demo
		`)
		compiled := heredoc.Doc(`
			annotations:
			  nginx.ingress.kubernetes.io/rewrite-target: /foo
			  app.kubernetes.io/name: demo
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(HaveLen(1))
		Expect(changes[0].Path).To(Equal(`annotations["nginx.ingress.kubernetes.io/rewrite-target"]`))
		Expect(changes[0].Op).To(Equal(OverlayChangeOpChanged))
		Expect(changes[0].StartLine).To(Equal(2))
		Expect(changes[0].EndLine).To(Equal(2))
	})

	It("does not confuse literal dollar key with root placeholder", func() {
		base := heredoc.Doc(`
			$: old
		`)
		compiled := heredoc.Doc(`
			$: new
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(Equal([]OverlayChange{
			{Path: `["$"]`, Op: OverlayChangeOpChanged, StartLine: 1, EndLine: 1},
		}))
	})

	It("treats map versus scalar type switches as changed", func() {
		base := heredoc.Doc(`
			image: nginx
		`)
		compiled := heredoc.Doc(`
			image:
			  repository: nginx
			  tag: "1.21"
		`)

		changes, err := DiffYAMLContent(base, compiled)
		Expect(err).NotTo(HaveOccurred())
		Expect(changes).To(HaveLen(1))
		Expect(changes[0].Path).To(Equal("image"))
		Expect(changes[0].Op).To(Equal(OverlayChangeOpChanged))
		Expect(changes[0].StartLine).To(BeNumerically(">", 0))
		Expect(changes[0].EndLine).To(BeNumerically(">=", changes[0].StartLine))
	})

	It("returns parse errors for invalid YAML", func() {
		_, err := DiffYAMLContent("a: 1", ":\n  -")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("parse compiled YAML"))
	})
})

var _ = Describe("parseYAMLPath", func() {
	It("parses dotted annotation path into three segments", func() {
		segments, err := parseYAMLPath(`annotations["nginx.ingress.kubernetes.io/rewrite-target"].enabled`)
		Expect(err).NotTo(HaveOccurred())
		Expect(segments).To(HaveLen(3))
		Expect(segments[0].key).To(Equal("annotations"))
		Expect(segments[1].key).To(Equal("nginx.ingress.kubernetes.io/rewrite-target"))
		Expect(segments[2].key).To(Equal("enabled"))
	})

	It("parses indexes after quoted keys", func() {
		segments, err := parseYAMLPath(`items["a.b"][0].name`)
		Expect(err).NotTo(HaveOccurred())
		Expect(segments).To(HaveLen(4))
		Expect(segments[0].key).To(Equal("items"))
		Expect(segments[1].key).To(Equal("a.b"))
		Expect(segments[2].index).NotTo(BeNil())
		Expect(*segments[2].index).To(Equal(0))
		Expect(segments[3].key).To(Equal("name"))
	})

	It("rejects trailing dots and empty segments", func() {
		_, err := parseYAMLPath("foo.")
		Expect(err).To(HaveOccurred())
		_, err = parseYAMLPath(".foo")
		Expect(err).To(HaveOccurred())
		_, err = parseYAMLPath(`annotations["unterminated`)
		Expect(err).To(HaveOccurred())
	})

	It("round-trips encoded special keys", func() {
		key := `nginx.ingress.kubernetes.io/rewrite-target`
		path := joinYAMLPath("annotations", key)
		Expect(path).To(Equal(`annotations["nginx.ingress.kubernetes.io/rewrite-target"]`))
		segments, err := parseYAMLPath(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(segments).To(Equal([]yamlPathSegment{
			{key: "annotations"},
			{key: key},
		}))
	})
})
