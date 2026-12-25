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

// Package pv 提供 PersistentVolume 资源的状态解析能力
package pv

import (
	"github.com/TencentBlueKing/gopkg/mapx"

	k8sstatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/status"
)

// Parse 解析 PersistentVolume 状态。
func Parse(manifest map[string]any) *k8sstatus.Result {
	if manifest == nil {
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}

	switch mapx.GetStr(manifest, "status.phase") {
	case "Available", "Bound":
		return &k8sstatus.Result{Code: k8sstatus.Healthy}
	case "Released":
		return &k8sstatus.Result{Code: k8sstatus.Progressing}
	case "Failed":
		return &k8sstatus.Result{Code: k8sstatus.Degraded, Message: "persistent volume failed"}
	default:
		return &k8sstatus.Result{Code: k8sstatus.Unknown}
	}
}
