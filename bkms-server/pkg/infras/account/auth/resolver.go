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
)

// ResolvedUser 是 UserResolver 从 HTTP 请求及认证上游解析出的原始身份数据。
//
// 解析器层仅负责提取并校验凭据、产出该结构，不涉及本地数据库读写、租户模式规整或请求上下文模型（RequestUser / Profile）；
// 租户规整与 Profile 持久化统一交由上层 Authenticator 完成。
type ResolvedUser struct {
	// Username 是凭据对应的蓝鲸用户名（bk_username）。
	Username string
	// TenantID 是认证上游返回的原始所属租户（单租户 bk-login 或长期 access_token 等场景下可能为空）。
	TenantID string
	// TimeZone 是认证上游返回的用户时区（未返回时为空）。
	TimeZone string
	// Cred 是从请求中提取到的原始凭据；即使上游校验失败也会保留，供上层构造 AnonymousUser。
	Cred UserCredential
	// UsernameOnly 标记该凭据校验上游仅能返回 username（如长期 access_token），
	// 不携带租户与时区快照，上层应读取本地已持久化的 Profile 而非覆盖写入。
	UsernameOnly bool
}

// UserResolver 从 HTTP 请求中提取特定类型的凭据并向对应认证源解析原始用户数据（ResolvedUser）。
type UserResolver interface {
	// Resolve 尝试从请求中提取并校验当前解析器负责的凭据：
	//   - matched 为 false 表示请求未携带本解析器负责的凭据，调用方可继续尝试后续解析器；
	//   - matched 为 true 且 err == nil 时，返回上游确认通过的 ResolvedUser；
	//   - matched 为 true 且 err != nil 时，凭据已命中但上游校验失败，
	//     返回保留了原始 Cred 的 ResolvedUser，不再回退到其他解析器。
	Resolve(ctx context.Context, req *http.Request) (resolved ResolvedUser, matched bool, err error)
}

// ChainUserResolvers 将多个 UserResolver 按顺序串联为一个解析器，返回第一个命中凭据的结果。
func ChainUserResolvers(resolvers ...UserResolver) UserResolver {
	return chainUserResolver(resolvers)
}

type chainUserResolver []UserResolver

func (c chainUserResolver) Resolve(ctx context.Context, req *http.Request) (ResolvedUser, bool, error) {
	for _, resolver := range c {
		if resolver == nil {
			continue
		}
		resolved, matched, err := resolver.Resolve(ctx, req)
		if matched {
			return resolved, true, err
		}
	}
	return ResolvedUser{}, false, nil
}
