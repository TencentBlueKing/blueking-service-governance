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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var _ = Describe("agent dispatch stage helpers", func() {
	It("normalizes BSON stages, replaces vmBuild dispatchType, and leaves inputs untouched", func() {
		input := []map[string]any{
			{
				"id": "stage-trigger",
				"containers": bson.A{
					bson.D{
						{Key: "@type", Value: "trigger"},
						{Key: "elements", Value: bson.A{bson.D{{Key: "@type", Value: "codeGitWebHookTrigger"}}}},
					},
				},
			},
			{
				"id": "stage-build",
				"containers": bson.A{
					bson.D{
						{Key: "@type", Value: "vmBuild"},
						{Key: "dispatchType", Value: bson.D{{Key: "buildType", Value: "PUBLIC_BUILD"}}},
						{Key: "elements", Value: bson.A{bson.D{{Key: "script", Value: "echo hi"}}}},
					},
				},
			},
		}

		// agentHashID 为空时保留模板默认调度段并完成 BSON 还原
		kept, err := applyAgentDispatchToStages(input, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(extractVMBuildDispatch(kept)).To(Equal(map[string]any{"buildType": "PUBLIC_BUILD"}))

		// agentHashID 非空时替换为第三方构建机调度，同时保留其余 stage 和容器字段
		applied, err := applyAgentDispatchToStages(input, "agent-hash-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(extractVMBuildDispatch(applied)).To(Equal(map[string]any{
			"buildType": "THIRD_PARTY_AGENT_ID",
			"agentType": "ID",
			"isEnv":     false,
			"isSingle":  true,
			"value":     "agent-hash-1",
		}))

		// 原输入未被就地修改
		origContainers := input[1]["containers"].(bson.A)
		origVM := origContainers[0].(bson.D)
		Expect(origVM[1].Key).To(Equal("dispatchType"))
		Expect(origVM[1].Value.(bson.D)[0].Value).To(Equal("PUBLIC_BUILD"))

		buildContainers := applied[1]["containers"].([]any)
		buildElems := buildContainers[0].(map[string]any)["elements"].([]any)
		Expect(buildElems[0].(map[string]any)["script"]).To(Equal("echo hi"))
	})

	It("returns errors when vmBuild container or targetDispatchConfig is missing", func() {
		noVMBuild := []map[string]any{
			{"id": "stage-1", "containers": []any{map[string]any{"@type": "trigger"}}},
		}
		_, err := applyAgentDispatchToStages(noVMBuild, "agent-1")
		Expect(err).To(HaveOccurred())

		_, err = replaceVMBuildDispatchInStages(makeVMBuildStages("DOCKER", "echo ok"), nil)
		Expect(err).To(HaveOccurred())
	})
})
