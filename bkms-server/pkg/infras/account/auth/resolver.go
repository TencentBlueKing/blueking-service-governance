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

// ResolvedUser 是凭据解析器从 HTTP 请求或认证上游解析出的原始身份数据。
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

// UserResolver 负责从 HTTP 请求中提取凭据并向对应认证源解析原始用户数据（ResolvedUser）。
//
// 解析拆为两阶段：
//  1. Extract 无 I/O 地检查并提取请求凭据（纯数据 UserCredential）；
//  2. 上层 Authenticator 依据 Resolver.Cacheable() 决定查缓存，还是调用 Resolve 回源校验。
type UserResolver interface {
	// Cacheable 返回该解析器产出的认证结果是否允许按凭据写入缓存（如开发测试头返回 false）。
	Cacheable() bool

	// Extract 无 I/O 检查请求是否携带本解析器负责的凭据：
	//   - matched 为 false 表示未携带，调用方可继续尝试后续解析器；
	//   - matched 为 true 时返回提取出的原始凭据，不再回退到其他解析器。
	Extract(req *http.Request) (cred UserCredential, matched bool)

	// Resolve 持已提取的凭据（必要时结合请求头）校验并解析原始用户数据，仅在未命中缓存或不可缓存时调用。
	Resolve(ctx context.Context, req *http.Request, cred UserCredential) (ResolvedUser, error)
}

// matchUserResolver 按顺序遍历解析器，返回第一个命中请求凭据的解析器与对应凭据。
func matchUserResolver(
	resolvers []UserResolver,
	req *http.Request,
) (UserResolver, UserCredential, bool) {
	for _, resolver := range resolvers {
		if cred, matched := resolver.Extract(req); matched {
			return resolver, cred, true
		}
	}
	return nil, UserCredential{}, false
}
