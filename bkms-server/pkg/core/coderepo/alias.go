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

package coderepo

import (
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/managed"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// ResolveAlias 确定代码库别名：蓝盾代码库用传入的别名，账密代码库由仓库地址生成
func ResolveAlias(provider sourcectl.Provider, repoURL, alias string) (string, error) {
	kind, err := KindOf(provider)
	if err != nil {
		return "", errors.Wrapf(err, "resolve alias of repository %s", repoURL)
	}
	switch kind {
	case KindBkCI:
		if alias == "" {
			return "", errors.Wrapf(ErrAliasRequired, "repository %s", repoURL)
		}
		return alias, nil
	case KindManaged:
		return managed.DeriveAlias(provider.Name, repoURL)
	default:
		return "", errors.Wrapf(sourcectl.ErrUnsupported, "resolve alias of %s repository", kind)
	}
}
