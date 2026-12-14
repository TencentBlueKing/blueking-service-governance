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
	"maps"
	"slices"

	"github.com/TencentBlueKing/gopkg/collection/set"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// Apply 按排序表投影快照，不为已删除的 Tag 生成空记录
func (o *TagOrder) Apply(snaps []snapshot.Image) []snapshot.Image {
	// 空页直接返回数组，不为全量快照构建索引
	items := make([]snapshot.Image, 0, len(o.Tags))
	if len(o.Tags) == 0 {
		return items
	}

	// 索引只保存位置，避免分页时复制整仓库的镜像详情
	positions := make(map[string]int, len(snaps))
	for i := range snaps {
		positions[snaps[i].Tag] = i
	}

	// 排序只引用 Tag 名称，详情始终来自本次读取的快照
	for _, tag := range o.Tags {
		if i, ok := positions[tag]; ok {
			items = append(items, snaps[i])
		}
	}

	return items
}

// Merge 按增量前置规则合并既有排序与当前快照全集：保旧序、剔已删、新增按自然降序前置
func (o *TagOrder) Merge(currentTags []string) {
	// 从全集逐个移除保留项，剩余的就是新增 Tag
	remaining := make(map[string]struct{}, len(currentTags))
	for _, tag := range currentTags {
		remaining[tag] = struct{}{}
	}

	// 沿用旧序；已删除或旧排序中重复出现的 Tag 都不再命中
	kept := make([]string, 0, len(o.Tags))
	for _, tag := range o.Tags {
		if _, ok := remaining[tag]; ok {
			kept = append(kept, tag)
			delete(remaining, tag)
		}
	}

	// 没有旧排序时所有 Tag 都属于新增项，自然降序即默认顺序
	if len(remaining) == 0 {
		o.Tags = kept
		return
	}

	added := slices.SortedFunc(maps.Keys(remaining), CompareTagNaturalDesc)
	o.Tags = append(added, kept...)
}

// Validate 校验提交的 tags 与当前快照全集构成严格双射
func (o *TagOrder) Validate(currentTags []string) error {
	// 数量不符时直接拒绝，避免部分排序覆盖全量记录
	snapSet := set.NewStringSetWithValues(currentTags)
	if len(o.Tags) != snapSet.Size() {
		return errors.Wrapf(ErrTagOrderMismatch, "expected %d tags, got %d", snapSet.Size(), len(o.Tags))
	}

	// 数量相同仍可能包含未知项或重复项
	seen := set.NewStringSet()
	for _, tag := range o.Tags {
		if !snapSet.Has(tag) {
			return errors.Wrapf(ErrTagOrderMismatch, "unknown tag %q", tag)
		}

		if seen.Has(tag) {
			return errors.Wrapf(ErrTagOrderMismatch, "duplicate tag %q", tag)
		}

		seen.Add(tag)
	}

	return nil
}
