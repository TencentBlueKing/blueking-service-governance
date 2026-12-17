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

	It("returns parse errors for invalid YAML", func() {
		_, err := DiffYAMLContent("a: 1", ":\n  -")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("parse compiled YAML"))
	})
})
