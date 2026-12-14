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
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// OrderedTagsResult 按平台排序规则整理后的基础镜像 Tag 查询结果
type OrderedTagsResult struct {
	Items          []snapshot.Image
	Total          int64
	SnapshotStatus *snapshot.RepoSnapshotStatus
}

// ListOrderedTags 返回平台管理页的全量排序结果，只读本地快照，不触发后台初始化
func (m *Manager) ListOrderedTags(ctx context.Context, imageID string) (*OrderedTagsResult, error) {
	return m.listAllOrderedTags(ctx, strings.TrimSpace(imageID), "")
}

// ListOrderedTagPage 按平台排序规则查询基础镜像 Tag；pageSize<=0 时返回全量且不触发后台初始化
// 读取 Image、TagOrder、snapshot.Image 和 RepoSnapshotStatus
func (m *Manager) ListOrderedTagPage(
	ctx context.Context, imageID, keyword string, page, pageSize int,
) (*OrderedTagsResult, error) {
	// 全量请求一次取齐详情，不构造包含整个仓库的 $in 条件
	imageID, keyword = strings.TrimSpace(imageID), strings.TrimSpace(keyword)
	if pageSize <= 0 {
		return m.listAllOrderedTags(ctx, imageID, keyword)
	}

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
	if page <= 0 || len(tags) == 0 || page-1 > (len(tags)-1)/pageSize {
		return result, nil
	}

	// 过滤不会改变保留项的相对顺序；只合并命中的名称，不写回排序
	order, err := m.loadTagOrder(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "load display order for image %s", imageID)
	}

	// 先对 Tag 名称切页，只投影当前页的镜像详情
	order.Merge(tags)
	start := (page - 1) * pageSize
	order.Tags = order.Tags[start:min(start+pageSize, len(order.Tags))]

	// $in 不保证结果顺序；两次读取之间已删除的 Tag 由 Apply 跳过
	snaps, err := snapshot.ListTagDetails(ctx, m.db, info.RepoKey, snapshot.TagIn(order.Tags))
	if err != nil {
		return nil, errors.Wrapf(err, "load tag page %d for image %s", page, imageID)
	}

	result.Items = order.Apply(snaps)
	return result, nil
}

func (m *Manager) listAllOrderedTags(ctx context.Context, imageID, keyword string) (*OrderedTagsResult, error) {
	// 管理端需要完整详情以便拖拽排序，查询不触发后台刷新
	snaps, status, err := m.loadTagSnapshots(ctx, imageID, keyword)
	if err != nil {
		return nil, errors.Wrapf(err, "list all tags for runtime image %s", imageID)
	}

	// 初始化期间仍返回同步状态，不必查询排序表
	if len(snaps) == 0 {
		return &OrderedTagsResult{Items: []snapshot.Image{}, SnapshotStatus: status}, nil
	}

	// 按已保存排序表与自然降序兜底排列所有命中项
	order, err := m.loadTagOrder(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "load display order for image %s", imageID)
	}

	order.Merge(collectTags(snaps))
	return &OrderedTagsResult{Items: order.Apply(snaps), Total: int64(len(snaps)), SnapshotStatus: status}, nil
}

// SaveTagOrder 保存或按自然降序重置基础镜像 Tag 排序；非重置时要求 tags 与快照全集严格双射
func (m *Manager) SaveTagOrder(
	ctx context.Context, imageID string, tags []string, reset bool,
) (*OrderedTagsResult, error) {
	// 保存时只读取当前本地全集，不触发后台初始化
	imageID = strings.TrimSpace(imageID)
	snaps, status, err := m.loadTagSnapshots(ctx, imageID, "")
	if err != nil {
		return nil, errors.Wrapf(err, "load tags for saving order of image %s", imageID)
	}

	// reset 走自然降序重排，否则做严格双射校验防止并发同步覆盖漏项
	currentTags := collectTags(snaps)
	order := &TagOrder{ImageID: imageID, Tags: tags}
	if reset {
		order.Tags = SortTagsNaturalDesc(currentTags)
	} else if err := order.Validate(currentTags); err != nil {
		return nil, errors.Wrapf(err, "validate tag order for %s", imageID)
	}

	// 持久化成功后用同一批快照组装响应
	if err := m.upsertTagOrder(ctx, order); err != nil {
		return nil, errors.Wrapf(err, "save tag order for %s", imageID)
	}

	return &OrderedTagsResult{Items: order.Apply(snaps), Total: int64(len(order.Tags)), SnapshotStatus: status}, nil
}

// loadTagSnapshots 按 Image 查询对应的 snapshot.Image 全集和 RepoSnapshotStatus
func (m *Manager) loadTagSnapshots(
	ctx context.Context, imageID, keyword string,
) ([]snapshot.Image, *snapshot.RepoSnapshotStatus, error) {
	// 全量读取与分页查询使用同一仓库和关键字口径
	info, err := m.resolveImageRepo(ctx, imageID)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "resolve snapshot repository for image %s", imageID)
	}

	snaps, err := snapshot.ListTagDetails(ctx, m.db, info.RepoKey, store.ContainsIgnoreCase(keyword, "tag"))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "load tag details for image %s", imageID)
	}

	// 即使没有快照也需要返回仓库同步状态
	status, err := snapshot.GetRepoStatus(ctx, m.db, info.RepoKey)
	return snaps, status, errors.Wrapf(err, "get snapshot status for image %s", imageID)
}

func (m *Manager) resolveImageRepo(ctx context.Context, imageID string) (*snapshot.RepoKeyInfo, error) {
	// 先确认目录记录存在，避免查询不存在的镜像触发初始化
	img, err := m.images.GetByID(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "get runtime image %s", imageID)
	}

	// 快照按仓库共享，展示排序按镜像 ID 独立维护
	info, err := m.snapshots.ResolveRepoKeyForRepository(img.Name)
	return info, errors.Wrapf(err, "resolve repository for %s", img.Name)
}

func collectTags(snaps []snapshot.Image) []string {
	return lo.Map(snaps, func(s snapshot.Image, _ int) string { return s.Tag })
}
