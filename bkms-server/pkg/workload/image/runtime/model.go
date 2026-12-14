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
	"strings"
	"time"
	"unicode/utf8"

	"github.com/distribution/reference"
	"github.com/pkg/errors"
)

var (
	// ErrInvalidRuntimeImage 基础镜像参数校验失败
	ErrInvalidRuntimeImage = errors.New("invalid runtime image")

	// ErrTagOrderNotFound 平台基础镜像 Tag 排序记录不存在
	ErrTagOrderNotFound = errors.New("runtime image tag order not found")
	// ErrTagOrderMismatch 提交的 Tag 排序集合与当前本地快照集合不一致
	ErrTagOrderMismatch = errors.New("runtime image tag order does not match current snapshots")

	// ErrRuntimeImageNotFound 运行时镜像记录不存在
	ErrRuntimeImageNotFound = errors.New("runtime image not found")

	// ErrRuntimeImageAlreadyExists 运行时镜像记录已存在
	ErrRuntimeImageAlreadyExists = errors.New("runtime image already exists")
)

// ImageType 平台运行时镜像类型
type ImageType string

const (
	// ImageTypeBuilder 构建镜像
	ImageTypeBuilder ImageType = "builder"
	// ImageTypeRunner 运行镜像
	ImageTypeRunner ImageType = "runner"

	// maxImageDescriptionLen 运行时镜像描述最大字符数
	maxImageDescriptionLen = 512
)

// Image 平台运行时镜像记录
type Image struct {
	// ID 记录 ID
	ID string `bson:"_id,omitempty"`
	// Type 镜像类型，取值为 builder 或 runner
	Type ImageType `bson:"type"`
	// Name 镜像仓库名称，不包含 tag 或 digest
	Name string `bson:"name"`
	// Description 描述
	Description string `bson:"description"`
	// CreatedAt 创建时间
	CreatedAt time.Time `bson:"createdAt"`
	// UpdatedAt 更新时间
	UpdatedAt time.Time `bson:"updatedAt"`
}

// Validate 校验运行时镜像记录
func (i *Image) Validate() error {
	// 普通校验不改动原始名称，只有创建目录时才使用归一化结果
	_, err := i.validateAndParseName()

	return errors.Wrap(err, "validate runtime image")
}

// validateAndParseName 校验镜像记录并返回解析后的仓库名，供创建时复用
func (i *Image) validateAndParseName() (reference.Named, error) {
	// 类型和名称均参与目录查重，必须在访问远端前完成校验
	if i == nil {
		return nil, errors.New("runtime image is nil")
	}

	if err := i.validateType(); err != nil {
		return nil, errors.Wrap(err, "validate image type")
	}

	// 保持名称错误优先于描述错误
	named, err := i.parseRepositoryName()
	if err != nil {
		return nil, errors.Wrap(err, "validate image name")
	}

	if err := i.validateDescription(); err != nil {
		return nil, errors.Wrap(err, "validate image description")
	}

	return named, nil
}

// validateType 校验镜像类型
func (i *Image) validateType() error {
	switch i.Type {
	case ImageTypeBuilder, ImageTypeRunner:
		return nil
	default:
		return errors.Errorf("unsupported runtime image type: %s", i.Type)
	}
}

// parseRepositoryName 校验镜像仓库名称
func (i *Image) parseRepositoryName() (reference.Named, error) {
	// 先去除首尾空白，避免只配置空白字符的镜像名称通过校验
	name := strings.TrimSpace(i.Name)
	if name == "" {
		return nil, errors.New("image name is required")
	}

	named, err := reference.ParseNormalizedNamed(name)
	if err != nil {
		return nil, errors.Wrapf(err, "invalid image name %s", name)
	}

	// 镜像仓库名称只接受 repository，不允许携带 tag 或 digest
	if !reference.IsNameOnly(named) {
		return nil, errors.Errorf("image name %s must not contain tag or digest", name)
	}

	return named, nil
}

// validateDescription 校验镜像描述长度
func (i *Image) validateDescription() error {
	if utf8.RuneCountInString(i.Description) > maxImageDescriptionLen {
		return errors.Errorf("image description must not exceed %d characters", maxImageDescriptionLen)
	}
	return nil
}

// TagOrder 平台基础镜像的 Tag 展示顺序记录（全局集合，imageID 唯一索引由迁移 000035 维护）
type TagOrder struct {
	ID        string    `bson:"_id,omitempty"`
	ImageID   string    `bson:"imageID"`
	Tags      []string  `bson:"tags"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
}
