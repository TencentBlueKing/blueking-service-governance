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

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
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

// buildReferenceFilter 引用详情与删除复查共用未删除的构建配置范围，包括非默认配置
func (img *Image) buildReferenceFilter() (store.Opt, error) {
	// 仅检查该类型对应的镜像字段，类型异常时不能跳过检查
	var field string
	switch img.Type {
	case ImageTypeBuilder:
		field = "codeRepo.platformBuildConfig.builderImage"
	case ImageTypeRunner:
		field = "codeRepo.platformBuildConfig.runnerImage"
	default:
		return nil, errors.Errorf("unsupported runtime image type %s for image %s", img.Type, img.ID)
	}

	// 使用库中真实仓库名匹配全部版本，不依赖当前 Tag 快照是否完整
	pattern, err := img.buildTaggedReferencePattern()
	if err != nil {
		return nil, errors.Wrapf(err, "build reference pattern for image %s", img.ID)
	}

	// 与 EffectiveImageBuildMode 一致：旧配置未写模式但有平台配置时仍生效
	return store.Combine(
		store.Where("deleted", false),
		store.Where("codeRepo.imageBuildMode", bson.M{"$in": bson.A{imagebuild.ImageBuildModePlatform, "", nil}}),
		store.Where(field, bson.M{"$regex": pattern}),
	), nil
}

// isReferencedByBuildConfig 跨租户复查最新引用，命中一条即停止
func (m *Manager) isReferencedByBuildConfig(ctx context.Context, img *Image) (bool, error) {
	// 复用引用详情的筛选条件，不加载应用和空间信息
	filter, err := img.buildReferenceFilter()
	if err != nil {
		return false, errors.Wrapf(err, "build deletion filter for image %s", img.ID)
	}

	used, err := store.Of(m.db, imagebuild.BuildConfigMeta).Exists(ctx, store.TenantAll(), filter)
	return used, errors.Wrapf(err, "query build configs referencing runtime image %s", img.ID)
}

// UpdateDescription 按基础镜像 ID 更新描述（允许清空），不改动其他字段
// 描述超长时返回校验错误，记录不存在时返回 ErrRuntimeImageNotFound
func (m *Manager) UpdateDescription(ctx context.Context, imageID, description string) error {
	// 与创建时使用相同的参数错误，调用方无需重复校验
	if err := (&Image{Description: description}).validateDescription(); err != nil {
		return errors.Wrapf(ErrInvalidRuntimeImage, "validate description for %s: %v", imageID, err)
	}

	// 只写描述，允许显式清空
	if err := m.images.Update(
		ctx, bson.M{"description": description}, store.ByID(strings.TrimSpace(imageID)),
	); err != nil {
		return errors.Wrapf(err, "update runtime image %s description", imageID)
	}

	return nil
}
