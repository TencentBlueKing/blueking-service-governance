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
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// Store 平台运行时镜像存储
type Store = store.GenericStore[Image]

// Meta 平台运行时镜像的存储元数据，写入完整文档前会去除名称首尾空白并校验各字段。
//
// 索引（由 golang-migrate 维护）：
// - 唯一：type + name
var Meta = store.Meta[Image]{
	Collection: "runtime_images",
	NotFound:   ErrRuntimeImageNotFound,
	Duplicate:  ErrRuntimeImageAlreadyExists,
	BeforeSave: []func(*Image) error{normalizeImage},
}

// normalizeImage 校验镜像记录并去除名称首尾空白
func normalizeImage(image *Image) error {
	if err := image.Validate(); err != nil {
		return err
	}
	image.Name = strings.TrimSpace(image.Name)
	return nil
}

// ByType 按镜像类型匹配
func ByType(imageType ImageType) store.Opt {
	return store.Where("type", imageType)
}

// ByTypeAndName 按镜像类型和仓库名称匹配，名称会先去除首尾空白
func ByTypeAndName(imageType ImageType, name string) store.Opt {
	return store.Combine(ByType(imageType), store.Where("name", strings.TrimSpace(name)))
}

// KeywordMatches 按名称或描述模糊匹配（不区分大小写），keyword 为空白时不过滤
func KeywordMatches(keyword string) store.Opt {
	return store.ContainsIgnoreCase(keyword, "name", "description")
}

// UpdateDescription 按基础镜像 ID 更新描述（允许清空），不改动其他字段与既有 Tag 排序
// 描述超长时返回校验错误，记录不存在时返回 ErrRuntimeImageNotFound
func (m *Manager) UpdateDescription(ctx context.Context, imageID, description string) error {
	// 与创建时使用相同的参数错误，调用方无需重复校验
	if err := (&Image{Description: description}).validateDescription(); err != nil {
		return errors.Wrapf(ErrInvalidRuntimeImage, "validate description for %s: %v", imageID, err)
	}

	// 只写描述，允许显式清空
	if err := m.images.Update(ctx, bson.M{"description": description}, store.ByID(strings.TrimSpace(imageID))); err != nil {
		return errors.Wrapf(err, "update runtime image %s description", imageID)
	}

	return nil
}

// TagOrderMeta 平台基础镜像 Tag 排序集合元数据
// 唯一索引：imageID，由迁移 000035 维护
var TagOrderMeta = store.Meta[TagOrder]{Collection: "runtime_image_tag_orders", NotFound: ErrTagOrderNotFound}

// loadTagOrder 为尚未保存排序的历史镜像返回空排序，查询时不写库
func (m *Manager) loadTagOrder(ctx context.Context, imageID string) (*TagOrder, error) {
	// 仅缺少记录时允许按自然降序兜底，读取失败不能当作没有自定义排序
	order, err := m.tagOrders.Get(ctx, store.Where("imageID", imageID))
	if errors.Is(err, ErrTagOrderNotFound) {
		return &TagOrder{ImageID: imageID}, nil
	}

	if err != nil {
		return nil, errors.Wrapf(err, "query tag order for %s", imageID)
	}

	return order, nil
}

func (m *Manager) upsertTagOrder(ctx context.Context, order *TagOrder) error {
	// 空排序也写成数组，避免 BSON null 与空列表混用
	if order.Tags == nil {
		order.Tags = []string{}
	}

	// 以镜像 ID 唯一定位，只更新排序字段
	_, err := m.tagOrders.Upsert(ctx, order, store.Where("imageID", order.ImageID), store.UpdateSelected("tags"))

	return errors.Wrapf(err, "upsert tag order for %s", order.ImageID)
}

// trySaveSyncedTagOrder 仅在排序基线未被其他请求改写时保存，返回 false 表示需使用新基线重新合并
func (m *Manager) trySaveSyncedTagOrder(ctx context.Context, order *TagOrder) (bool, error) {
	// 首次写入只允许新增，若已有排序说明其他请求已完成初始化
	if order.ID == "" {
		err := m.tagOrders.Create(ctx, order)
		if errors.Is(err, store.ErrDuplicate) {
			return false, nil
		}

		return err == nil, errors.Wrapf(err, "initialize tag order for %s", order.ImageID)
	}

	// 版本不匹配时保留新排序，交给同步流程重读并合并
	err := m.tagOrders.Update(ctx, order, store.ByID(order.ID),
		store.Where("updatedAt", order.UpdatedAt), store.UpdateSelected("tags"))
	if errors.Is(err, ErrTagOrderNotFound) {
		return false, nil
	}

	return err == nil, errors.Wrapf(err, "update synced tag order for %s", order.ImageID)
}
