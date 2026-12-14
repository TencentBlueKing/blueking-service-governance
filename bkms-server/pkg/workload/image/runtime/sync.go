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
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

const (
	remoteProbeTimeout = 15 * time.Second
	// 仅重试本地排序合并，避免持续编辑时同步请求无限等待
	maxTagOrderAttempts = 3
)

var (
	// ErrRemoteRegistryUnreachable 远端镜像仓库不可达、超时或鉴权失败
	ErrRemoteRegistryUnreachable = errors.New("remote image repository is unreachable")
	// ErrRemoteRepositoryEmpty 远端镜像仓库中不存在任何 Tag
	ErrRemoteRepositoryEmpty = errors.New("remote image repository has no tags")
)

// Sync 手动同步指定基础镜像的 Tag 快照，并将新增 Tag 按自然降序整体前置插入排序表
// 读取 Image，刷新 snapshot.Image 和 TagOrder
func (m *Manager) Sync(ctx context.Context, imageID string) (*snapshot.RefreshResult, error) {
	// 排序按镜像维护，快照按仓库共享
	imageID = strings.TrimSpace(imageID)
	info, err := m.resolveImageRepo(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve image %s for sync", imageID)
	}

	// 刷新前先取排序基线（存量无 TagOrder 时以刷新前本地快照的自然降序为基线），保证首次增量同步也能前置新 Tag
	order, err := m.loadTagOrderBaseline(ctx, imageID, info.RepoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "load tag order baseline for %s", imageID)
	}

	// 同步前先探活远端可达且非空，避免远端 404/空响应触发 snapshot 清空本地快照与自定义排序
	result, err := m.snapshots.RefreshSnapshotsWithTagLoader(ctx, m.probeRemoteTags, info)
	if err != nil {
		return nil, errors.Wrapf(err, "refresh runtime image %s", imageID)
	}

	// 其他请求已取得刷新权，本次不拉远端、不覆盖排序
	if result.Status == snapshot.RefreshResultRefreshing {
		return result, nil
	}

	// 快照已落库后屏蔽请求取消，避免快照与 TagOrder 失步
	if _, err := m.updateTagOrder(context.WithoutCancel(ctx), order, info.RepoKey); err != nil {
		return nil, errors.Wrapf(err, "sync tag order for %s", imageID)
	}

	return result, nil
}

// probeRemoteTags 只接受非空的远端全集，探活结果直接参与快照差异计算
func (m *Manager) probeRemoteTags(ctx context.Context, info *snapshot.RepoKeyInfo) ([]string, error) {
	// 限时只覆盖远端访问，后续快照写入不受探活超时影响
	probeCtx, cancel := context.WithTimeout(ctx, remoteProbeTimeout)
	defer cancel()

	tags, err := registry.New(info.Username, info.Password, true).ListAllTags(probeCtx, info.RepoName)
	if err != nil {
		return nil, errors.Wrapf(ErrRemoteRegistryUnreachable, "list remote tags of %s: %v", info.RepoName, err)
	}

	if len(tags) == 0 {
		return nil, errors.Wrapf(ErrRemoteRepositoryEmpty, "repository %s returned 0 tags", info.RepoName)
	}

	return tags, nil
}

// initializeSnapshots 复用创建前的探活结果初始化 snapshot.Image 和 TagOrder，返回本地数量和 RepoSnapshotStatus
func (m *Manager) initializeSnapshots(
	ctx context.Context, info *snapshot.RepoKeyInfo, img *Image, remoteTags []string,
) (*ImageWithStatus, *snapshot.RefreshResult, error) {
	// 仍由快照服务获取刷新权、过滤删除标记并调度详情任务，不再二次拉取远端
	loadProbedTags := func(context.Context, *snapshot.RepoKeyInfo) ([]string, error) {
		return remoteTags, nil
	}

	result, err := m.snapshots.RefreshSnapshotsWithTagLoader(ctx, loadProbedTags, info)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "initialize snapshots for %s", info.RepoName)
	}

	// 共享仓库已有刷新在途时也只展示本地快照及实际状态，与目录列表口径一致
	persistCtx := context.WithoutCancel(ctx)
	status, err := snapshot.GetRepoStatus(persistCtx, m.db, info.RepoKey)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "get initial snapshot status for %s", info.RepoName)
	}

	// 首次按自然降序初始化，写入失败由创建流程回滚目录
	count, err := m.updateTagOrder(persistCtx, &TagOrder{ImageID: img.ID}, info.RepoKey)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "save initial order for %s", info.RepoName)
	}

	return &ImageWithStatus{Image: *img, TagCount: count, SnapshotStatus: status}, result, nil
}

// loadTagOrderBaseline 优先读取 TagOrder，旧镜像缺少排序时再查询 snapshot.Image
func (m *Manager) loadTagOrderBaseline(ctx context.Context, imageID, repoKey string) (*TagOrder, error) {
	// 已有手动排序时不需要读取旧快照
	order, err := m.loadTagOrder(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "read saved order for %s", imageID)
	}

	if len(order.Tags) > 0 {
		return order, nil
	}

	// 读取失败不能视作空基线，否则新增 Tag 会和旧 Tag 混排
	tags, err := snapshot.ListAllTags(ctx, m.db, repoKey)
	if err != nil {
		return nil, errors.Wrapf(err, "list previous tags for %s", repoKey)
	}

	order.Tags = SortTagsNaturalDesc(tags)
	return order, nil
}

// updateTagOrder 按刷新后实际保留的 snapshot.Image 合并 TagOrder，不把已屏蔽的 Tag 写回排序
func (m *Manager) updateTagOrder(ctx context.Context, order *TagOrder, repoKey string) (int64, error) {
	// 首次沿用刷新前的基线；冲突后重读排序和快照，避免把并发保存的顺序或新增项丢掉
	for attempt := range maxTagOrderAttempts {
		if attempt > 0 {
			latest, err := m.loadTagOrder(ctx, order.ImageID)
			if err != nil {
				return 0, errors.Wrapf(err, "reload tag order for %s", order.ImageID)
			}

			order = latest
		}

		// 远端全集可能包含删除标记命中的条目，最终以本地快照为准
		currentTags, err := snapshot.ListAllTags(ctx, m.db, repoKey)
		if err != nil {
			return 0, errors.Wrapf(err, "list refreshed tags for %s", repoKey)
		}

		// 以获取基线时的版本为准，保留同步期间用户保存的排序
		order.Merge(currentTags)
		saved, err := m.trySaveSyncedTagOrder(ctx, order)
		if err != nil {
			return 0, errors.Wrapf(err, "persist merged tag order for %s", order.ImageID)
		}

		if saved {
			return int64(len(currentTags)), nil
		}
	}

	return 0, errors.Errorf(
		"tag order for image %s changed during all %d attempts",
		order.ImageID,
		maxTagOrderAttempts,
	)
}
