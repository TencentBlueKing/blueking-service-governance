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
	"context"
	"slices"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/collection/set"
	"github.com/distribution/reference"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

const remoteProbeTimeout = 15 * time.Second

var (
	// ErrInvalidRuntimeImage 基础镜像参数校验失败
	ErrInvalidRuntimeImage = errors.New("invalid runtime image")
	// ErrRemoteRegistryUnreachable 远端镜像仓库不可达、超时或鉴权失败
	ErrRemoteRegistryUnreachable = errors.New("remote image repository is unreachable")
	// ErrRemoteRepositoryEmpty 远端镜像仓库中不存在任何 Tag
	ErrRemoteRepositoryEmpty = errors.New("remote image repository has no tags")
	// ErrTagOrderNotFound 平台基础镜像 Tag 排序记录不存在
	ErrTagOrderNotFound = errors.New("runtime image tag order not found")
	// ErrTagOrderMismatch 提交的 Tag 排序集合与当前本地快照集合不一致
	ErrTagOrderMismatch = errors.New("runtime image tag order does not match current snapshots")
)

// TagOrder 平台基础镜像的 Tag 展示顺序记录（全局集合，imageID 唯一索引由迁移 000031 维护）
type TagOrder struct {
	ID        string    `bson:"_id,omitempty"`
	ImageID   string    `bson:"imageID"`
	Tags      []string  `bson:"tags"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

// TagOrderMeta 平台基础镜像 Tag 排序集合元数据
var TagOrderMeta = store.Meta[TagOrder]{Collection: "runtime_image_tag_orders", NotFound: ErrTagOrderNotFound}

// ImageWithStatus 基础镜像记录及其本地快照统计与同步状态
type ImageWithStatus struct {
	Image          Image
	TagCount       int64
	SnapshotStatus *snapshot.RepoSnapshotStatus
}

// OrderedTagsResult 按平台排序规则整理后的基础镜像 Tag 查询结果
type OrderedTagsResult struct {
	Items          []snapshot.Image
	Total          int64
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
	return &Manager{db, store.Of(db, Meta), store.Of(db, TagOrderMeta), snapshot.NewService(db)}
}

// ListWithStatus 按类型和关键字查询平台基础镜像列表，并批量补齐 Tag 数量与同步状态
func (m *Manager) ListWithStatus(ctx context.Context, imageType ImageType, keyword string) ([]ImageWithStatus, error) {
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

	// 批量聚合仓库 Tag 数与同步状态，避免 N+1 查询
	repoKeys := make([]string, len(list))
	for i, img := range list {
		info, rErr := m.snapshots.ResolveRepoKeyForRepository(img.Name)
		if rErr != nil {
			return nil, errors.Wrapf(rErr, "resolve repo key for %s", img.Name)
		}
		repoKeys[i] = info.RepoKey
	}

	counts, err := snapshot.CountTagsByRepoKeys(ctx, m.db, repoKeys)
	if err != nil {
		return nil, errors.Wrap(err, "count runtime image snapshot tags")
	}
	statuses, err := snapshot.ListRepoStatuses(ctx, m.db, repoKeys)
	if err != nil {
		return nil, errors.Wrap(err, "list runtime image snapshot statuses")
	}

	return lo.Map(list, func(img Image, i int) ImageWithStatus {
		return ImageWithStatus{Image: img, TagCount: counts[repoKeys[i]], SnapshotStatus: statuses[repoKeys[i]]}
	}), nil
}

// Create 添加平台基础镜像：先校验参数、规范化仓库名、查重与 15s 远端探活，全部通过后才落库并初始化快照与排序
func (m *Manager) Create(
	ctx context.Context, imageType ImageType, name, description string,
) (*ImageWithStatus, *snapshot.RefreshResult, error) {
	img := &Image{Type: imageType, Name: strings.TrimSpace(name), Description: description}
	if err := img.Validate(); err != nil {
		return nil, nil, errors.Wrapf(ErrInvalidRuntimeImage, "%v", err)
	}
	// 统一归一化为 FamiliarName，确保与构建校验器 ParseTaggedImageReference 的查询口径一致
	if named, err := reference.ParseNormalizedNamed(img.Name); err == nil {
		img.Name = reference.FamiliarName(named)
	}

	// 同 type + name 已存在直接拒绝
	if _, err := m.images.Get(ctx, ByTypeAndName(img.Type, img.Name)); err == nil {
		return nil, nil, errors.Wrapf(ErrRuntimeImageAlreadyExists, "%s/%s", img.Type, img.Name)
	} else if !errors.Is(err, ErrRuntimeImageNotFound) {
		return nil, nil, errors.Wrapf(err, "check runtime image existence %s/%s", img.Type, img.Name)
	}

	// 落库前 15s 超时探活远端仓库：不可达或无 Tag 一律不落库
	probedTags, err := m.probeRemoteTags(ctx, img.Name)
	if err != nil {
		return nil, nil, err
	}

	// 写入目录、同步快照并按自然降序初始化排序表；同步失败时回滚目录记录，避免残留不可删除的脏数据
	if err = m.images.Create(ctx, img); err != nil {
		return nil, nil, errors.Wrapf(err, "create %s runtime image %s", img.Type, img.Name)
	}
	syncRes, tagCount, err := m.syncAndUpdateOrder(ctx, img, probedTags)
	if err != nil {
		_ = m.images.Delete(context.WithoutCancel(ctx), store.ByID(img.ID))
		return nil, nil, errors.Wrapf(err, "initial sync runtime image %s", img.Name)
	}

	return &ImageWithStatus{Image: *img, TagCount: tagCount}, syncRes, nil
}

// UpdateDescription 按基础镜像 ID 更新描述（允许清空），不改动其他字段与既有 Tag 排序
func (m *Manager) UpdateDescription(ctx context.Context, imageID, description string) error {
	if err := (&Image{Description: description}).validateDescription(); err != nil {
		return errors.Wrapf(ErrInvalidRuntimeImage, "%v", err)
	}
	return UpdateDescriptionByID(ctx, m.images, imageID, description)
}

// Sync 手动同步指定基础镜像的 Tag 快照，并将新增 Tag 按自然降序整体前置插入排序表
func (m *Manager) Sync(ctx context.Context, imageID string) (*snapshot.RefreshResult, error) {
	img, err := m.images.GetByID(ctx, strings.TrimSpace(imageID))
	if err != nil {
		return nil, errors.Wrapf(err, "get runtime image %s for sync", imageID)
	}

	// 同步前先探活远端可达且非空，避免远端 404/空响应触发 snapshot 清空本地快照与自定义排序
	probedTags, err := m.probeRemoteTags(ctx, img.Name)
	if err != nil {
		return nil, err
	}

	syncRes, _, err := m.syncAndUpdateOrder(ctx, img, probedTags)
	return syncRes, err
}

// ListOrderedTagPage 按平台排序规则查询基础镜像 Tag；pageSize<=0 时返回全量且不触发后台初始化
func (m *Manager) ListOrderedTagPage(
	ctx context.Context, imageID, keyword string, page, pageSize int,
) (*OrderedTagsResult, error) {
	img, err := m.images.GetByID(ctx, strings.TrimSpace(imageID))
	if err != nil {
		return nil, errors.Wrapf(err, "get runtime image %s for listing tags", imageID)
	}

	trimmed := strings.TrimSpace(keyword)
	snaps, status, err := m.snapshots.ListAllRepositorySnapshots(ctx, img.Name, pageSize > 0 && trimmed == "")
	if err != nil {
		return nil, errors.Wrapf(err, "list repository snapshots for %s", img.Name)
	}

	// 按已保存排序表与自然降序兜底排全量顺序，再按需过滤与切页
	ordered := []snapshot.Image{}
	if len(snaps) > 0 {
		existing, oErr := m.getTagOrderTags(ctx, img.ID)
		if oErr != nil {
			return nil, errors.Wrapf(oErr, "get tag order for %s", img.ID)
		}
		snapTags := lo.Map(snaps, func(s snapshot.Image, _ int) string { return s.Tag })
		ordered = reorderSnapshots(snaps, mergeTagOrder(existing, snapTags))
	}
	if trimmed != "" {
		lower := strings.ToLower(trimmed)
		ordered = lo.Filter(ordered, func(s snapshot.Image, _ int) bool {
			return strings.Contains(strings.ToLower(s.Tag), lower)
		})
	}

	total := int64(len(ordered))
	if pageSize > 0 {
		if page <= 0 || page-1 >= (len(ordered)+pageSize-1)/pageSize {
			ordered = []snapshot.Image{}
		} else {
			start := (page - 1) * pageSize
			ordered = ordered[start:min(start+pageSize, len(ordered))]
		}
	}
	return &OrderedTagsResult{Items: ordered, Total: total, SnapshotStatus: status}, nil
}

// SaveTagOrder 保存或按自然降序重置基础镜像 Tag 排序；非重置时要求 tags 与快照全集严格双射
func (m *Manager) SaveTagOrder(
	ctx context.Context, imageID string, tags []string, reset bool,
) (*OrderedTagsResult, error) {
	img, err := m.images.GetByID(ctx, strings.TrimSpace(imageID))
	if err != nil {
		return nil, errors.Wrapf(err, "get runtime image %s for saving tag order", imageID)
	}

	snaps, status, err := m.snapshots.ListAllRepositorySnapshots(ctx, img.Name, false)
	if err != nil {
		return nil, errors.Wrapf(err, "list snapshots for %s", img.Name)
	}

	snapTags := lo.Map(snaps, func(s snapshot.Image, _ int) string { return s.Tag })

	// reset 走自然降序重排，否则做严格双射校验防止并发同步覆盖漏项
	targetOrder := tags
	if reset {
		targetOrder = SortTagsNaturalDesc(snapTags)
	} else if err = validateTagOrderBijection(tags, snapTags); err != nil {
		return nil, errors.Wrapf(err, "validate tag order for %s", img.ID)
	}

	if err = m.upsertTagOrder(ctx, img.ID, targetOrder); err != nil {
		return nil, errors.Wrapf(err, "save tag order for %s", img.ID)
	}
	return &OrderedTagsResult{
		Items: reorderSnapshots(snaps, targetOrder), Total: int64(len(targetOrder)), SnapshotStatus: status,
	}, nil
}

func (m *Manager) probeRemoteTags(ctx context.Context, repoName string) ([]string, error) {
	probeCtx, cancel := context.WithTimeout(ctx, remoteProbeTimeout)
	defer cancel()
	tags, err := registry.New("", "", true).ListAllTags(probeCtx, repoName)
	if err != nil {
		return nil, errors.Wrapf(ErrRemoteRegistryUnreachable, "list remote tags of %s: %v", repoName, err)
	}
	if len(tags) == 0 {
		return nil, errors.Wrapf(ErrRemoteRepositoryEmpty, "repository %s returned 0 tags", repoName)
	}
	return tags, nil
}

func (m *Manager) syncAndUpdateOrder(
	ctx context.Context, img *Image, probedTags []string,
) (*snapshot.RefreshResult, int64, error) {
	info, err := m.snapshots.ResolveRepoKeyForRepository(img.Name)
	if err != nil {
		return nil, 0, errors.Wrapf(err, "resolve repo key for %s", img.Name)
	}

	// 刷新前先取排序基线（存量无 TagOrder 时以刷新前本地快照的自然降序为基线），保证首次增量同步也能前置新 Tag
	existing, err := m.getTagOrderTags(ctx, img.ID)
	if err != nil {
		return nil, 0, errors.Wrapf(err, "get tag order for %s", img.ID)
	}
	if len(existing) == 0 {
		if preTags, lErr := snapshot.ListAllTags(ctx, m.db, info.RepoKey); lErr == nil && len(preTags) > 0 {
			existing = SortTagsNaturalDesc(preTags)
		}
	}

	syncRes, err := m.snapshots.RefreshRepositorySnapshots(ctx, img.Name)
	if err != nil {
		return nil, 0, errors.Wrapf(err, "refresh snapshots for %s", img.Name)
	}

	// 快照已落库后屏蔽请求取消，避免快照与 TagOrder 失步
	persistCtx := context.WithoutCancel(ctx)
	if syncRes.Status == snapshot.RefreshResultRefreshing {
		if len(existing) == 0 && len(probedTags) > 0 {
			_ = m.upsertTagOrder(persistCtx, img.ID, SortTagsNaturalDesc(probedTags))
		}
		return syncRes, int64(len(probedTags)), nil
	}

	currentTags, err := snapshot.ListAllTags(persistCtx, m.db, info.RepoKey)
	if err != nil {
		return nil, 0, errors.Wrapf(err, "list refreshed tags for %s", img.Name)
	}
	if err = m.upsertTagOrder(persistCtx, img.ID, mergeTagOrder(existing, currentTags)); err != nil {
		return nil, 0, errors.Wrapf(err, "update tag order for %s", img.ID)
	}
	return syncRes, int64(len(currentTags)), nil
}

func (m *Manager) getTagOrderTags(ctx context.Context, imageID string) ([]string, error) {
	order, err := m.tagOrders.Get(ctx, store.Where("imageID", strings.TrimSpace(imageID)))
	if errors.Is(err, ErrTagOrderNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrapf(err, "query tag order for %s", imageID)
	}
	return order.Tags, nil
}

func (m *Manager) upsertTagOrder(ctx context.Context, imageID string, tags []string) error {
	if tags == nil {
		tags = []string{}
	}
	_, err := m.tagOrders.Upsert(
		ctx, &TagOrder{ImageID: imageID, Tags: tags},
		store.Where("imageID", strings.TrimSpace(imageID)), store.UpdateSelected("tags"),
	)
	return errors.Wrapf(err, "upsert tag order for %s", imageID)
}

func reorderSnapshots(snaps []snapshot.Image, orderedTags []string) []snapshot.Image {
	byTag := lo.SliceToMap(snaps, func(s snapshot.Image) (string, snapshot.Image) { return s.Tag, s })
	return lo.FilterMap(orderedTags, func(tag string, _ int) (snapshot.Image, bool) {
		snap, ok := byTag[tag]
		return snap, ok
	})
}

type naturalSegment struct {
	isNum bool
	raw   string
}

// SortTagsNaturalDesc 返回按自然降序排列的 Tag 副本：数字开头优先于纯文本开头，
// 按交替的文本/无溢出数值段逐段降序比较，共享前缀段一致时更长的变体在前
func SortTagsNaturalDesc(tags []string) []string {
	sorted := slices.Clone(tags)
	slices.SortFunc(sorted, CompareTagNaturalDesc)
	return sorted
}

// CompareTagNaturalDesc 按自然降序比较两个 Tag，返回负数表示 a 应排在 b 之前
func CompareTagNaturalDesc(a, b string) int {
	if a == b {
		return 0
	}
	// 数字开头的版本/日期 Tag 统一排在 latest、stable 等非数字开头 Tag 之前
	aDigit, bDigit := len(a) > 0 && isDigit(a[0]), len(b) > 0 && isDigit(b[0])
	if aDigit != bDigit {
		return lo.Ternary(aDigit, -1, 1)
	}

	segsA, segsB := splitSegments(a), splitSegments(b)
	for i := range min(len(segsA), len(segsB)) {
		sa, sb := segsA[i], segsB[i]
		if sa.isNum != sb.isNum {
			return lo.Ternary(sa.isNum, -1, 1)
		}
		if sa.isNum {
			na, nb := strings.TrimLeft(sa.raw, "0"), strings.TrimLeft(sb.raw, "0")
			if c := cmp.Or(cmp.Compare(len(nb), len(na)), strings.Compare(nb, na)); c != 0 {
				return c
			}
		} else if c := strings.Compare(sb.raw, sa.raw); c != 0 {
			return c
		}
	}
	// 共享前缀段一致时更长的变体在前（如 1.26.5-alpine3.24 > 1.26.5），兜底按原串降序
	return cmp.Or(cmp.Compare(len(segsB), len(segsA)), strings.Compare(b, a))
}

func splitSegments(s string) []naturalSegment {
	if s == "" {
		return nil
	}
	segs := make([]naturalSegment, 0, 8)
	start, curr := 0, isDigit(s[0])
	for i := 1; i < len(s); i++ {
		if next := isDigit(s[i]); next != curr {
			segs = append(segs, naturalSegment{isNum: curr, raw: s[start:i]})
			start, curr = i, next
		}
	}
	return append(segs, naturalSegment{isNum: curr, raw: s[start:]})
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// mergeTagOrder 按增量前置规则合并既有排序与当前快照全集：保旧序、剔已删、新增按自然降序前置
func mergeTagOrder(existingOrder, snapshotTags []string) []string {
	if len(snapshotTags) == 0 {
		return []string{}
	}
	uniq := lo.Uniq(snapshotTags)
	if len(existingOrder) == 0 {
		return SortTagsNaturalDesc(uniq)
	}
	snapSet, seen := set.NewStringSetWithValues(uniq), set.NewStringSet()
	kept := lo.Filter(existingOrder, func(tag string, _ int) bool {
		if !snapSet.Has(tag) || seen.Has(tag) {
			return false
		}
		seen.Add(tag)
		return true
	})
	added := lo.Filter(uniq, func(tag string, _ int) bool { return !seen.Has(tag) })
	return append(SortTagsNaturalDesc(added), kept...)
}

// validateTagOrderBijection 校验提交的 tags 与当前快照全集构成严格双射
func validateTagOrderBijection(submitted, snapTags []string) error {
	snapSet := set.NewStringSetWithValues(snapTags)
	if len(submitted) != snapSet.Size() {
		return errors.Wrapf(ErrTagOrderMismatch, "expected %d tags, got %d", snapSet.Size(), len(submitted))
	}
	seen := set.NewStringSet()
	for _, tag := range submitted {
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
