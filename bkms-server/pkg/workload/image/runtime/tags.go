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
	"context"
	"slices"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// OrderedTagsResult 按自然降序排列的基础镜像 Tag 查询结果
type OrderedTagsResult struct {
	Items          []snapshot.Image
	Total          int64
	SnapshotStatus *snapshot.RepoSnapshotStatus
}

// ListOrderedTags 读取 Image 对应的全量 snapshot.Image 和 RepoSnapshotStatus，不触发后台初始化
func (m *Manager) ListOrderedTags(ctx context.Context, imageID string) (*OrderedTagsResult, error) {
	// 管理端需要完整详情以便本地搜索，不构造包含整个仓库的 $in 条件
	info, err := m.resolveImageRepo(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve snapshot repository for image %s", imageID)
	}

	// 即使没有快照也需要返回仓库同步状态
	status, err := snapshot.GetRepoStatus(ctx, m.db, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "get snapshot status for image %s", imageID)
	}

	// 全量读取与分页查询采用同一套数字分段比较规则
	items, err := snapshot.ListTagDetails(ctx, m.db, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "load tag details for image %s", imageID)
	}

	slices.SortFunc(items, compareImageTags)
	return &OrderedTagsResult{Items: items, Total: int64(len(items)), SnapshotStatus: status}, nil
}

// ListOrderedTagPage 读取 Image、snapshot.Image 和 RepoSnapshotStatus，按自然降序分页
func (m *Manager) ListOrderedTagPage(
	ctx context.Context, imageID, keyword string, page, pageSize int,
) (*OrderedTagsResult, error) {
	// 排序和详情查询必须使用同一个仓库实例
	info, err := m.resolveImageRepo(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve repository for tag page of image %s", imageID)
	}

	// 只有未过滤的分页查询能在快照为空时触发后台初始化
	tags, status, err := m.snapshots.ListRepositoryTags(ctx, info, keyword)
	if err != nil {
		return nil, errors.Wrapf(err, "list tags for runtime image %s", imageID)
	}

	// 先判断页码是否越界，再计算偏移，避免大页码乘法溢出
	result := &OrderedTagsResult{Items: []snapshot.Image{}, Total: int64(len(tags)), SnapshotStatus: status}
	if page <= 0 || pageSize <= 0 || len(tags) == 0 || page-1 > (len(tags)-1)/pageSize {
		return result, nil
	}

	// 先对命中的 Tag 名称排序切页，只投影当前页的镜像详情
	tags = SortTagsNaturalDesc(tags)
	start := (page - 1) * pageSize
	pageTags := tags[start : start+min(pageSize, len(tags)-start)]
	items, err := snapshot.ListTagDetails(ctx, m.db, info.RepoKey, snapshot.TagIn(pageTags))
	if err != nil {
		return nil, errors.Wrapf(err, "load tag page %d for image %s", page, imageID)
	}

	// $in 不保证结果顺序；只对当前页实际查到的条目恢复自然降序
	slices.SortFunc(items, compareImageTags)
	result.Items = items
	return result, nil
}

func compareImageTags(a, b snapshot.Image) int {
	return CompareTagNaturalDesc(a.Tag, b.Tag)
}
