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

// Package mask 提供用于展示的字符串脱敏
package mask

import (
	"unicode/utf8"

	"github.com/samber/lo"
)

// String 脱敏字符串，用于展示密钥等敏感内容。
// 长度不少于 keep 的三倍时保留首尾各 keep 个字符，超过 keep 时只保留末尾 keep 个字符，否则全部遮蔽。
// keep 小于等于 0 时全部遮蔽
func String(s string, keep int) string {
	if keep <= 0 {
		return "****"
	}
	length := utf8.RuneCountInString(s)
	switch {
	case length >= keep*3:
		return lo.Substring(s, 0, uint(keep)) + "****" + lo.Substring(s, -keep, uint(keep))
	case length > keep:
		return "****" + lo.Substring(s, -keep, uint(keep))
	default:
		return "****"
	}
}
