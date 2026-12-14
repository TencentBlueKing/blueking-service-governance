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

	"github.com/distribution/reference"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// ImageWithStatus 基础镜像记录及其本地快照统计与同步状态
type ImageWithStatus struct {
	Image          Image
	TagCount       int64
	SnapshotStatus *snapshot.RepoSnapshotStatus
}

// Manager 封装平台基础镜像目录维护、远端探活、快照同步与 Tag 排序管理
type Manager struct {
	db        *mongo.Database
	images    *Store
	tagOrders *store.GenericStore[TagOrder]
	snapshots *snapshot.Service
}

// NewManager 创建平台基础镜像管理器
func NewManager(db *mongo.Database) *Manager {
	return &Manager{
		db:        db,
		images:    store.Of(db, Meta),
		tagOrders: store.Of(db, TagOrderMeta),
		snapshots: snapshot.NewService(db),
	}
}

// ListWithStatus 按类型和关键字查询平台基础镜像列表，并批量补齐 Tag 数量与同步状态
// 读取 Image、snapshot.Image 和 snapshot.RepoSnapshotStatus
func (m *Manager) ListWithStatus(ctx context.Context, imageType ImageType, keyword string) ([]ImageWithStatus, error) {
	// 禁止未指定镜像类型的全目录查询
	if err := (&Image{Type: imageType}).validateType(); err != nil {
		return nil, errors.Wrapf(ErrInvalidRuntimeImage, "%v", err)
	}

	// 按镜像名升序查询目录
	list, err := m.images.List(ctx, ByType(imageType), KeywordMatches(keyword), store.Asc("name"))
	if err != nil {
		return nil, errors.Wrapf(err, "list %s runtime images", imageType)
	}

	if len(list) == 0 {
		return []ImageWithStatus{}, nil
	}

	// 保留目录顺序，按相同下标关联仓库统计
	repoKeys := make([]string, len(list))
	for i, img := range list {
		info, resolveErr := m.snapshots.ResolveRepoKeyForRepository(img.Name)
		if resolveErr != nil {
			return nil, errors.Wrapf(resolveErr, "resolve repo key for %s", img.Name)
		}

		repoKeys[i] = info.RepoKey
	}

	// 批量聚合仓库 Tag 数与同步状态，避免 N+1 查询
	counts, err := snapshot.CountTagsByRepoKeys(ctx, m.db, repoKeys)
	if err != nil {
		return nil, errors.Wrap(err, "count runtime image snapshot tags")
	}

	// 状态查询失败不能当作未初始化
	statuses, err := snapshot.ListRepoStatuses(ctx, m.db, repoKeys)
	if err != nil {
		return nil, errors.Wrap(err, "list runtime image snapshot statuses")
	}

	// 尚未生成快照的仓库返回零数量和空状态
	return lo.Map(list, func(img Image, i int) ImageWithStatus {
		key := repoKeys[i]
		return ImageWithStatus{Image: img, TagCount: counts[key], SnapshotStatus: statuses[key]}
	}), nil
}

// Create 添加平台基础镜像：先校验参数、规范化仓库名、查重与 15s 远端探活，全部通过后才落库并初始化快照与排序
// 写入 Image、snapshot.Image 和 TagOrder
func (m *Manager) Create(
	ctx context.Context, imageType ImageType, name, description string,
) (*ImageWithStatus, *snapshot.RefreshResult, error) {
	// 参数错误或同类型镜像已存在时不访问远端
	img := &Image{Type: imageType, Name: name, Description: description}
	if err := m.prepareImage(ctx, img); err != nil {
		return nil, nil, errors.Wrapf(err, "prepare %s runtime image %s", imageType, name)
	}

	// 探活和初始化共用同一仓库实例
	info, err := m.snapshots.ResolveRepoKeyForRepository(img.Name)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "resolve repo key for %s", img.Name)
	}

	// 落库前 15s 超时探活远端仓库：不可达或无 Tag 一律不落库
	remoteTags, err := m.probeRemoteTags(ctx, info)
	if err != nil {
		return nil, nil, errors.Wrapf(err, "probe runtime image %s before creation", img.Name)
	}

	// 唯一索引兜底并发创建，只有写入成功的请求负责初始化
	if err = m.images.Create(ctx, img); err != nil {
		return nil, nil, errors.Wrapf(err, "create %s runtime image %s", img.Type, img.Name)
	}

	// 写入目录、同步快照并按自然降序初始化排序表；同步失败时回滚目录记录，避免残留不可删除的脏数据
	item, result, err := m.initializeSnapshots(ctx, info, img, remoteTags)
	if err != nil {
		// 快照由同仓库的镜像共享，只回滚本次创建的目录记录
		if rollbackErr := m.images.Delete(context.WithoutCancel(ctx), store.ByID(img.ID)); rollbackErr != nil {
			return nil, nil, errors.Wrapf(
				err,
				"initial sync %s failed; rollback image %s: %v",
				img.Name,
				img.ID,
				rollbackErr,
			)
		}

		return nil, nil, errors.Wrapf(err, "initial sync runtime image %s", img.Name)
	}

	return item, result, nil
}

func (m *Manager) prepareImage(ctx context.Context, img *Image) error {
	// 统一归一化为 FamiliarName，确保与构建校验器 ParseTaggedImageReference 的查询口径一致
	named, err := img.validateAndParseName()
	if err != nil {
		return errors.Wrapf(ErrInvalidRuntimeImage, "%v", err)
	}

	img.Name = reference.FamiliarName(named)

	// 同 type + name 已存在直接拒绝
	_, err = m.images.Get(ctx, ByTypeAndName(img.Type, img.Name))
	if errors.Is(err, ErrRuntimeImageNotFound) {
		return nil
	}

	if err != nil {
		return errors.Wrapf(err, "check runtime image existence %s/%s", img.Type, img.Name)
	}

	return errors.Wrapf(ErrRuntimeImageAlreadyExists, "%s/%s", img.Type, img.Name)
}
