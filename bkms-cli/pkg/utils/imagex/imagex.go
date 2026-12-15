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

// Package imagex provides image reference utility functions.
package imagex

import "strings"

// Tag 从镜像引用中提取 tag；输入本身是 tag 或没有 tag 时原样返回。
// 最后一个冒号位于最后一个斜杠之后才视为 tag 分隔符，避免把 registry 端口当成 tag。
func Tag(image string) string {
	image = strings.TrimSpace(image)
	slashIndex := strings.LastIndex(image, "/")
	colonIndex := strings.LastIndex(image, ":")
	if colonIndex > slashIndex {
		return image[colonIndex+1:]
	}
	return image
}
