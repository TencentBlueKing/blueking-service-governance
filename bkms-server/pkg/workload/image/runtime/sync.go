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
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

const remoteProbeTimeout = 15 * time.Second

var (
	// ErrRemoteRegistryUnreachable 远端镜像仓库不可达、超时或鉴权失败
	ErrRemoteRegistryUnreachable = errors.New("remote image repository is unreachable")
	// ErrRemoteRepositoryEmpty 远端镜像仓库中不存在任何 Tag
	ErrRemoteRepositoryEmpty = errors.New("remote image repository has no tags")
)

// Sync 读取 Image，手动刷新指定基础镜像的 snapshot.Image 和 snapshot.RepoSnapshotStatus
func (m *Manager) Sync(ctx context.Context, imageID string) (*snapshot.RefreshResult, error) {
	// 同仓库的基础镜像共享快照和刷新状态
	info, err := m.resolveImageRepo(ctx, imageID)
	if err != nil {
		return nil, errors.Wrapf(err, "resolve image %s for sync", imageID)
	}

	// 取得刷新权后才探活，避免远端 404/空响应触发 snapshot 清空本地快照
	result, err := m.snapshots.RefreshSnapshotsWithTagLoader(ctx, m.probeRemoteTags, info)
	return result, errors.Wrapf(err, "refresh runtime image %s", imageID)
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

// initializeSnapshots 复用创建前的探活结果初始化 snapshot.Image，返回本地数量和 RepoSnapshotStatus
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

	// 远端全集可能包含删除标记命中的条目，最终以本地快照为准
	count, err := store.Of(m.db, snapshot.ImageMeta).Count(persistCtx, snapshot.InRepo(info.RepoKey))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "count initial snapshots for %s", info.RepoName)
	}

	return &ImageWithStatus{Image: *img, TagCount: count, SnapshotStatus: status}, result, nil
}
