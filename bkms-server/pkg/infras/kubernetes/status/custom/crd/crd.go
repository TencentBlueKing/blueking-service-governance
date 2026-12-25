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

// Package crd 提供 CustomResourceDefinition 资源的状态解析能力
package crd

import (
	"github.com/TencentBlueKing/gopkg/mapx"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
)

// Parse 解析 CustomResourceDefinition 状态：校验 NamesAccepted 与 Established 条件。
func Parse(manifest map[string]any) *k8sstatus.Result {
	if manifest == nil {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	namesAccepted := getCondition(manifest, "NamesAccepted")
	if namesAccepted != nil && mapx.GetStr(namesAccepted, "status") == "False" {
		return &k8sstatus.Result{
			Code:    k8sstatus.Degraded,
			Message: combineMessage(mapx.GetStr(namesAccepted, "reason"), mapx.GetStr(namesAccepted, "message")),
		}
	}

	established := getCondition(manifest, "Established")
	if established != nil && mapx.GetStr(established, "status") == "True" {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	// CRD 刚创建尚未被 apiextensions-apiserver 完成建表时可能暂无 conditions
	if established == nil && namesAccepted == nil {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	return &k8sstatus.Result{
		Code:    k8sstatus.Progressing,
		Message: combineMessage(mapx.GetStr(established, "reason"), mapx.GetStr(established, "message")),
	}
}

func getCondition(manifest map[string]any, condType string) map[string]any {
	for _, item := range mapx.GetList(manifest, "status.conditions") {
		cond, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if mapx.GetStr(cond, "type") == condType {
			return cond
		}
	}
	return nil
}

func combineMessage(reason, message string) string {
	if reason != "" && message != "" {
		return reason + ": " + message
	}
	if reason != "" {
		return reason
	}
	return message
}
