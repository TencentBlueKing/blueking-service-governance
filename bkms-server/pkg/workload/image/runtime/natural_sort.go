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

package runtime

import (
	"cmp"
	"slices"
	"strings"

	"github.com/samber/lo"
)

// SortTagsNaturalDesc 返回按自然降序排列的 Tag 副本：数字开头优先于纯文本开头，
// 按交替的文本/无溢出数值段逐段降序比较，共享前缀段一致时更长的变体在前
func SortTagsNaturalDesc(tags []string) []string {
	// 保留输入顺序，调用方可能仍要用原始列表进行集合校验
	sorted := slices.Clone(tags)
	slices.SortFunc(sorted, CompareTagNaturalDesc)

	return sorted
}

// CompareTagNaturalDesc 按自然降序比较两个 Tag，返回负数表示 a 应排在 b 之前
func CompareTagNaturalDesc(a, b string) int {
	if a == b {
		return 0
	}

	// 只扫描到首个不同的段，避免每次比较都为两个完整 Tag 分配切片
	left, right := a, b
	for left != "" && right != "" {
		// 数字开头的版本/日期 Tag 统一排在 latest、stable 等非数字开头 Tag 之前
		numeric := isDigit(left[0])
		if numeric != isDigit(right[0]) {
			return lo.Ternary(numeric, -1, 1)
		}

		// 数字段去掉前导零后先比位数，等长才按字典序比较，避免整数溢出
		x, y := cutTagSegment(left), cutTagSegment(right)
		left, right = left[len(x):], right[len(y):]
		if numeric {
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if c := cmp.Compare(len(y), len(x)); c != 0 {
				return c
			}
		}

		if c := strings.Compare(y, x); c != 0 {
			return c
		}
	}

	// 共享前缀段一致时更长的变体在前（如 1.26.5-alpine3.24 > 1.26.5），兜底按原串降序
	return cmp.Or(cmp.Compare(len(right), len(left)), strings.Compare(b, a))
}

// cutTagSegment 返回非空 Tag 剩余部分的首个连续数字段或文本段
func cutTagSegment(s string) string {
	// 数字与文本交界即为分段边界
	numeric := isDigit(s[0])
	for i := 1; i < len(s); i++ {
		if isDigit(s[i]) != numeric {
			return s[:i]
		}
	}

	return s
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
