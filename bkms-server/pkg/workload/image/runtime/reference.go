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
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"github.com/pkg/errors"
)

// ImageReference 描述包含 tag 的镜像引用解析结果
type ImageReference struct {
	// Name 镜像仓库名称，不包含 tag 或 digest
	Name string
	// Tag 镜像标签名
	Tag string
}

// ParseTaggedImageReference 将完整镜像引用解析为镜像仓库名称和 tag
func ParseTaggedImageReference(image string) (*ImageReference, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return nil, errors.New("image reference is required")
	}

	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return nil, errors.Wrapf(err, "invalid image reference %s", image)
	}
	if _, ok := named.(reference.Digested); ok {
		return nil, errors.Errorf("image reference %s must not contain digest", image)
	}

	tagged, ok := named.(reference.Tagged)
	if !ok || tagged.Tag() == "" {
		return nil, errors.Errorf("image reference %s must contain tag", image)
	}

	return &ImageReference{
		Name: reference.FamiliarName(named),
		Tag:  tagged.Tag(),
	}, nil
}

// buildTaggedReferencePattern 匹配构建配置中指向同一仓库的任意 Tag，与 ParseTaggedImageReference 的归一化规则一致
func (i *Image) buildTaggedReferencePattern() (string, error) {
	// 仓库名包含点号和端口等字符，必须按字面量匹配
	named, err := i.parseRepositoryName()
	if err != nil {
		return "", errors.Wrapf(err, "parse runtime image repository %s", i.Name)
	}

	// Docker Hub 引用可能保存为短名、完整名或旧域名，官方镜像还可省略 library/
	pattern := regexp.QuoteMeta(named.Name())
	if reference.Domain(named) == "docker.io" {
		name := reference.FamiliarName(named)
		pattern = regexp.QuoteMeta(name)
		if !strings.Contains(name, "/") {
			pattern = `(?:library/)?` + pattern
		}

		pattern = `(?:(?:index\.)?docker\.io/)?` + pattern
	}

	// 必须完整匹配 repo:tag，避免同名前缀或仓库端口被误判为引用
	return `^\s*` + pattern + `:` + reference.TagRegexp.String() + `\s*$`, nil
}
