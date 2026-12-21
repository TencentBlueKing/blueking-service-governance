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

// Package baseregistry 描述平台登记的官方基础镜像仓库，以及镜像引用是否落在该仓库
package baseregistry

import "strings"

// Registry 官方基础镜像仓库。Host 固定，具体镜像用命名空间/镜像名区分
type Registry struct {
	Host     string
	Username string
	Password string
}

// ContainsRepo 判断镜像引用是否落在该仓库。只比较完整首段 host[:port]，路径和标签不参与匹配
func (r Registry) ContainsRepo(repoName string) bool {
	if r.Host == "" {
		return false
	}

	host, path, found := strings.Cut(strings.TrimSpace(repoName), "/")
	return found && path != "" && strings.EqualFold(host, r.Host)
}
