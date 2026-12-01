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
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/datatype"
)

const (
	// vmBuildContainerType 蓝盾构建容器的多态类型标识
	vmBuildContainerType = "vmBuild"
	// dispatchBuildTypeThirdPartyAgentID 蓝盾按单台 Agent ID 调度第三方构建机的 buildType
	dispatchBuildTypeThirdPartyAgentID = "THIRD_PARTY_AGENT_ID"
	// dispatchAgentTypeID 按 AgentHashID 指定单台构建机的 agentType 枚举值
	dispatchAgentTypeID = "ID"
)

// applyAgentDispatchToStages 深拷贝并规范化 stages，按工作空间绑定的构建机生成调度段
//
// agentHashID 为空时保留模板自带的默认调度段，避免在代码中硬编码公共构建机类型；
// agentHashID 非空时将所有 vmBuild 容器的 dispatchType 替换为单台第三方构建机调度，保留容器其余字段
func applyAgentDispatchToStages(stages []map[string]any, agentHashID string) ([]map[string]any, error) {
	if agentHashID == "" {
		cloned, err := datatype.CloneViaJSON(stages)
		if err != nil {
			return nil, errors.Wrap(err, "clone pipeline stages")
		}
		return cloned, nil
	}
	return replaceVMBuildDispatchInStages(stages, newThirdPartyAgentDispatchConfig(agentHashID))
}

// replaceVMBuildDispatchInStages 深拷贝并规范化 stages，将所有 vmBuild 容器的 dispatchType 替换为目标调度配置，
// 保留其余 stage 及容器字段不变
func replaceVMBuildDispatchInStages(
	stages []map[string]any, targetDispatchConfig map[string]any,
) ([]map[string]any, error) {
	if len(targetDispatchConfig) == 0 {
		return nil, errors.New("targetDispatchConfig is empty")
	}

	cloned, err := datatype.CloneViaJSON(stages)
	if err != nil {
		return nil, errors.Wrap(err, "clone pipeline stages")
	}
	replaced := 0
	for _, stage := range cloned {
		containers, ok := stage["containers"].([]any)
		if !ok {
			continue
		}
		for _, item := range containers {
			container, ok := item.(map[string]any)
			if !ok || !isVMBuildContainer(container) {
				continue
			}
			copiedDispatch, copyErr := datatype.CloneViaJSON(targetDispatchConfig)
			if copyErr != nil {
				return nil, errors.Wrap(copyErr, "clone targetDispatchConfig")
			}
			container["dispatchType"] = copiedDispatch
			replaced++
		}
	}
	if replaced == 0 {
		return nil, errors.New("no vmBuild container found in pipeline stages")
	}
	return cloned, nil
}

func isVMBuildContainer(container map[string]any) bool {
	return container["@type"] == vmBuildContainerType || container["classType"] == vmBuildContainerType
}

func newThirdPartyAgentDispatchConfig(agentHashID string) map[string]any {
	return map[string]any{
		"buildType": dispatchBuildTypeThirdPartyAgentID,
		"agentType": dispatchAgentTypeID,
		"isEnv":     false,
		"isSingle":  true,
		"value":     agentHashID,
	}
}
