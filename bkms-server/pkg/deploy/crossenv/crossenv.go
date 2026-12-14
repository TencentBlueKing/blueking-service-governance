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

// Package crossenv 跨环境部署：一次请求对 AppModel 应用的多个环境下发部署，单个环境失败不影响其他环境
package crossenv

// UpdateMode 跨环境部署的更新方式
type UpdateMode string

const (
	// UpdateModeFull 镜像+配置：以指定镜像 Tag 重新部署，与 CLI 的 Full 更新模式一致
	UpdateModeFull UpdateMode = "full"
	// UpdateModeConfig 仅配置：各环境沿用最新部署记录的镜像 Tag 重新部署
	UpdateModeConfig UpdateMode = "config"
	// UpdateModeImage 仅镜像：以指定镜像 Tag 原地更新全部实例（原地重启）
	UpdateModeImage UpdateMode = "image"
)

// RequiresImageTag 只有修改镜像时需要指定镜像 Tag
func (m UpdateMode) RequiresImageTag() bool {
	return m == UpdateModeFull || m == UpdateModeImage
}
