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

package rainbow

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// maxURLLength 七彩石页面地址的最大长度（字符数）。
const maxURLLength = 2048

// ErrInvalidURL 七彩石页面地址不合法。
var ErrInvalidURL = errors.New("invalid rainbow tconf url")

// NormalizeURL 校验并规范化七彩石页面地址：仅支持 https、不带用户信息、长度不超过 2048。
// 规则镜像服务端 rainbowtconf 的 NormalizeURL（bkms-server/pkg/extension/rainbowtconf/service.go），
// 以便在发请求前本地给出友好报错。强要求的原因：入口页面会以 iframe 嵌入，https 避免混合内容；
// 禁止 userinfo 是因为 URL 不应内嵌用户名/密码凭据。
func NormalizeURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", errors.Wrap(ErrInvalidURL, "url must not be blank")
	}
	if n := utf8.RuneCountInString(u); n > maxURLLength {
		return "", errors.Wrapf(ErrInvalidURL, "url is too long (%d > %d)", n, maxURLLength)
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return "", errors.Wrap(ErrInvalidURL, "parse url")
	}
	if parsed.Scheme != "https" {
		return "", errors.Wrap(ErrInvalidURL, "only https url is supported")
	}
	if parsed.Hostname() == "" {
		return "", errors.Wrap(ErrInvalidURL, "url host must not be empty")
	}
	if parsed.User != nil {
		return "", errors.Wrap(ErrInvalidURL, "url must not contain user info")
	}
	return u, nil
}

// Set 校验地址后设置应用的七彩石入口（首次配置或修改）。
func Set(ctx context.Context, cli client.Client, appID, rawURL string) (*client.RainbowTConfOutput, error) {
	u, err := NormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}
	return cli.SetRainbowTConf(ctx, appID, u)
}
