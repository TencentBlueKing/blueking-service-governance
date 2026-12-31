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

package status

import "github.com/TencentBlueKing/gopkg/mapx"

// GetCondition 返回 status.conditions 中首个匹配指定类型的条件。
func GetCondition(manifest map[string]any, condType string) map[string]any {
	for _, item := range mapx.GetList(manifest, "status.conditions") {
		if cond, ok := item.(map[string]any); ok && mapx.GetStr(cond, "type") == condType {
			return cond
		}
	}

	return nil
}

// CombineMessage 将 reason 和 message 合并为一条消息。
func CombineMessage(reason, message string) string {
	if reason == "" {
		return message
	}

	if message == "" {
		return reason
	}

	return reason + ": " + message
}
