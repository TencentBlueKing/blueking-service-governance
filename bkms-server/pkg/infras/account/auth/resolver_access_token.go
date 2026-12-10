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
	"strings"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
)

// AccessTokenResolver 基于长期有效的访问令牌（Authorization: Bearer <access_token>）向令牌服务校验并解析用户名。
//
// 令牌校验服务（SSM 或蓝鲸 API 网关令牌服务）仅返回 username，因此产出的 ResolvedUser 标记 UsernameOnly=true，
// 由上层 Authenticator 从本地 userprofile 存储补齐完整 Profile。
type AccessTokenResolver struct {
	tokenClient usertoken.TokenClient
}

// NewAccessTokenResolver 创建基于长期访问令牌的用户解析器。
func NewAccessTokenResolver(tokenClient usertoken.TokenClient) *AccessTokenResolver {
	if tokenClient == nil {
		panic("auth: NewAccessTokenResolver requires non-nil TokenClient")
	}
	return &AccessTokenResolver{tokenClient: tokenClient}
}

// Resolve 从 Authorization 请求头提取 Bearer access_token 并向令牌服务校验用户名。
func (r *AccessTokenResolver) Resolve(ctx context.Context, req *http.Request) (ResolvedUser, bool, error) {
	accessToken := BearerToken(req)
	if accessToken == "" {
		return ResolvedUser{}, false, nil
	}

	cred := UserCredential{AccessToken: accessToken}
	username, err := r.tokenClient.GetUserInfo(ctx, accessToken)
	if err != nil {
		return ResolvedUser{Cred: cred}, true, errors.Wrap(err, "calling token service by access token")
	}
	return ResolvedUser{
		Username:     username,
		Cred:         cred,
		UsernameOnly: true,
	}, true, nil
}

// BearerToken 获取 Authorization 请求头中的 Bearer access token，不存在时返回空字符串。
func BearerToken(request *http.Request) string {
	parts := strings.Fields(request.Header.Get("Authorization"))
	if len(parts) != 2 || parts[0] != "Bearer" {
		return ""
	}
	return parts[1]
}
