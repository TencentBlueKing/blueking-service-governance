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

package auth

import (
	"context"
	"net/http"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
)

// LoginTicketResolver 基于蓝鲸短期登录票据（bk_token 或 bk_ticket，通常来自浏览器 Cookie 或代理请求头）
// 调用 AuthBackend（bk-login）实时校验并解析原始用户数据。
//
// 命名为 LoginTicket 以与长期有效的 API 访问令牌（AccessToken）区分；
// types.go 中的 UserCredential 则是承载任意一种凭据（含登录票据与访问令牌）的通用结构体。
type LoginTicketResolver struct {
	backend     AuthBackend
	backendType string
}

// NewLoginTicketResolver 创建基于短期登录票据的用户解析器。
func NewLoginTicketResolver(backend AuthBackend, backendType string) *LoginTicketResolver {
	if backend == nil {
		panic("auth: NewLoginTicketResolver requires non-nil AuthBackend")
	}
	return &LoginTicketResolver{
		backend:     backend,
		backendType: backendType,
	}
}

// Resolve 从请求中提取短期登录票据并向认证后端换取原始用户数据。
func (r *LoginTicketResolver) Resolve(ctx context.Context, req *http.Request) (ResolvedUser, bool, error) {
	ticket := r.backend.GetUserCredential(req)
	if ticket == "" {
		return ResolvedUser{}, false, nil
	}

	cred := newLoginTicketCredential(r.backendType, ticket)
	userInfo, err := r.backend.GetUserInfo(ctx, ticket)
	if err != nil {
		return ResolvedUser{Cred: cred}, true, errors.Wrap(err, "calling auth backend by login ticket")
	}
	return ResolvedUser{
		Username: userInfo.ID,
		TenantID: userInfo.TenantID,
		TimeZone: userInfo.TimeZone,
		Cred:     cred,
	}, true, nil
}

func newLoginTicketCredential(backendType, ticket string) UserCredential {
	if backendType == config.AuthBackendBkTicket {
		return UserCredential{BkTicket: ticket}
	}
	return UserCredential{BkToken: ticket}
}
