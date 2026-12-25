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

// Package job 提供 Job 资源的状态解析能力
package job

import (
	"github.com/TencentBlueKing/gopkg/mapx"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
	workloadstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status/workload"
)

// Parse 解析批处理 Job 状态：优先判断 Suspended / Failed / Complete 条件，未达终态按 Progressing 处理。
func Parse(manifest map[string]any) *k8sstatus.Result {
	if manifest == nil {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	if cond := workloadstatus.GetCondition(manifest, "Suspended"); cond != nil &&
		mapx.GetStr(cond, "status") == "True" {
		return &k8sstatus.Result{Code: k8sstatus.Suspended}
	}

	if cond := workloadstatus.GetCondition(manifest, "Failed"); cond != nil && mapx.GetStr(cond, "status") == "True" {
		return &k8sstatus.Result{
			Code:    k8sstatus.Degraded,
			Message: workloadstatus.CombineMessage(mapx.GetStr(cond, "reason"), mapx.GetStr(cond, "message")),
		}
	}

	if cond := workloadstatus.GetCondition(manifest, "Complete"); cond != nil &&
		mapx.GetStr(cond, "status") == "True" {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	// 兼容缺少 conditions 的简化对象：仅在明确达到期望完成数（默认 1）且无活跃 Pod 时判定 Healthy
	active := mapx.GetInt64(manifest, "status.active")
	succeeded := mapx.GetInt64(manifest, "status.succeeded")
	completions := mapx.GetInt64(manifest, "spec.completions")
	if completions <= 0 {
		completions = 1
	}

	if active == 0 && succeeded >= completions {
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	}

	return &k8sstatus.Result{Code: k8sstatus.Progressing}
}
