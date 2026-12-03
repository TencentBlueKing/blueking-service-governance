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
	"encoding/json"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
)

const (
	// BKAuthKey for http header or trpc metadata
	BKAuthKey = "X-Bk-Authed-User-Info"
	// BKCredentialKey for http header or trpc metadata
	BKCredentialKey = "X-Bk-Authed-User-Credential" //nolint:gosec // G101: header name, not a credential

	// CredKeyAccessToken 认证凭据类型：access_token
	CredKeyAccessToken = "access_token"
)

// RequestUser 表示请求上下文中的用户身份（已认证的 User 或未认证的 AnonymousUser）。
type RequestUser interface {
	GetID() string
	GetProfile() userprofile.Profile
	Credential() UserCredential
	IsAuthenticated() bool
}

// User 为完成认证的请求用户对象，组合可用状态的用户资料（Profile）与本次请求的认证凭据（Cred）。
type User struct {
	// ID 是用户唯一标识（与 Profile.Username 一致）。
	// 作为兼容特例保留导出字段，避免全仓存量调用点大规模改动；其余用户资料属性统一通过 Profile 访问。
	ID string

	// Profile 是当前用户的资料；经认证链路写入请求上下文时始终处于已持久化且 TenantID 有效的可用状态。
	Profile userprofile.Profile

	// Cred 是本次请求携带的用户认证凭据。
	Cred UserCredential
}

// NewUser 根据用户资料与请求认证凭据构造 User，保持 ID 与 Profile.Username 一致。
func NewUser(profile userprofile.Profile, cred UserCredential) User {
	return User{
		ID:      profile.Username,
		Profile: profile,
		Cred:    cred,
	}
}

// NewUserByID 根据用户名（及至多一个可选凭据）构造 User，供单测或命令行工具等不经 HTTP 认证链路的场景使用；
// 由此构造的 User 仅填充 Profile.Username（TenantID / TimeZone 为空），需要租户信息时应使用 NewUser 或 WithProfile。
// 传入超过一个凭据时直接 panic。
func NewUserByID(id string, cred ...UserCredential) User {
	if len(cred) > 1 {
		panic("auth: NewUserByID accepts at most one UserCredential")
	}
	var c UserCredential
	if len(cred) == 1 {
		c = cred[0]
	}
	return NewUser(userprofile.Profile{Username: id}, c)
}

// GetID 返回用户唯一标识（username）。
func (u User) GetID() string { return u.ID }

// GetProfile 返回当前用户的 Profile。
func (u User) GetProfile() userprofile.Profile { return u.Profile }

// Credential 返回用户认证凭据。
func (u User) Credential() UserCredential { return u.Cred }

// IsAuthenticated 对 User 恒为 true。
func (u User) IsAuthenticated() bool { return true }

// userJSON 是 User 在异步任务（taskq envelope）等 JSON 序列化场景下的对外快照投影：
// 保留历史字段名（id / tenantId / timeZone）并排除 userprofile.Profile 的持久化元数据（_id / createdAt / updatedAt）。
// 若 userprofile.Profile 新增业务字段，下方 profileFieldsGuard 会在编译期报错，提醒评估是否同步到此结构。
type userJSON struct {
	ID       string         `json:"id"`
	TenantID string         `json:"tenantId,omitempty"`
	TimeZone string         `json:"timeZone,omitempty"`
	Cred     UserCredential `json:"credential,omitempty"`
}

// profileFieldsGuard 在编译期校验 userprofile.Profile 的字段集合是否变更，防止新增字段时遗漏同步 userJSON。
var _ = func(p userprofile.Profile) {
	type profileFieldsGuard struct {
		ID        bson.ObjectID
		TenantID  string
		Username  string
		TimeZone  string
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	_ = profileFieldsGuard(p)
}

// MarshalJSON 保持与存量 taskq 异步消息一致的 JSON 结构，避免泄漏 MongoDB 零值 _id / 时间戳字段。
func (u User) MarshalJSON() ([]byte, error) {
	return json.Marshal(userJSON{
		ID:       u.ID,
		TenantID: u.Profile.TenantID,
		TimeZone: u.Profile.TimeZone,
		Cred:     u.Cred,
	})
}

// UnmarshalJSON 反序列化时同步恢复 ID 与内含的 Profile。
func (u *User) UnmarshalJSON(data []byte) error {
	var raw userJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*u = NewUser(
		userprofile.Profile{
			Username: raw.ID,
			TenantID: raw.TenantID,
			TimeZone: raw.TimeZone,
		},
		raw.Cred,
	)
	return nil
}

// AnonymousUser 表示未认证的匿名用户。
type AnonymousUser struct {
	Cred UserCredential `json:"credential,omitempty"`
}

// GetID 返回空用户 ID。
func (u AnonymousUser) GetID() string { return "" }

// GetProfile 对匿名用户返回零值 Profile。
func (u AnonymousUser) GetProfile() userprofile.Profile { return userprofile.Profile{} }

// Credential 返回已捕获但尚未通过认证的凭据。
func (u AnonymousUser) Credential() UserCredential { return u.Cred }

// IsAuthenticated 对 AnonymousUser 恒为 false。
func (u AnonymousUser) IsAuthenticated() bool { return false }

// UserCredential 是用来认证用户的凭证数据，一般情况下，CLI 等工具主要用 AccessToken 字段
// 进行认证，Web 端则使用 bk_ticket 或 bk_token 字段（视平台配置而定）。长期凭证 AccessToken 与短
// 期凭证 bk_ticket/bk_token 不会同时存在。
type UserCredential struct {
	// AccessToken 是用户的访问令牌，有效时间较长，以天为单位。
	AccessToken string `json:"accessToken,omitempty"`

	// BkTicket 是一种短期用户凭证，可用作用户认证凭证，有效时间以小时为单位。
	BkTicket string `json:"bkTicket,omitempty"`

	// BkToken 是一种短期用户凭证，和 BkTicket 功能类似。
	BkToken string `json:"bkToken,omitempty"`

	// UnknownValues 用来存在当前未知的凭证数据，大部分情况下本字段不会被使用，仅在特殊情况比如单元
	// 测试时可能会被用到。
	UnknownValues []string `json:"unknownValues,omitempty"`
}

// IsEmpty 判断 UserCredential 是否为空。
func (c UserCredential) IsEmpty() bool {
	return c.AccessToken == "" && c.BkTicket == "" && c.BkToken == "" && len(c.UnknownValues) == 0
}

// CredKey 返回当前有效凭据的 key。
func (c UserCredential) CredKey() string {
	switch {
	case c.AccessToken != "":
		return CredKeyAccessToken
	case c.BkTicket != "":
		return usertoken.CredentialBkTicket
	case c.BkToken != "":
		return usertoken.CredentialBkToken
	default:
		return ""
	}
}

// CredValue 返回当前有效凭据的值。
func (c UserCredential) CredValue() string {
	switch {
	case c.AccessToken != "":
		return c.AccessToken
	case c.BkTicket != "":
		return c.BkTicket
	case c.BkToken != "":
		return c.BkToken
	default:
		return ""
	}
}
