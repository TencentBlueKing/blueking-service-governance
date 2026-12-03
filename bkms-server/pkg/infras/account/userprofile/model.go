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

// Package userprofile 维护 bkms-server 本地的可信用户资料模型与持久化访问接口。
package userprofile

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Profile 是 bkms-server 本地维护的可信赖、可直接读取的用户资料模型，
// 让服务端各模块在仅持有 username（无浏览器登录态或不便每次回源外部接口）时也能在本地获取可靠的用户属性。
//
// 数据来源与一致性：
//   - 字段值来自认证上游（如 bk-login userinfo）返回结果的快照，由认证上层完成单/多租户规整后写入。
//   - 账号的所属租户（TenantID）写入时始终为有效非空值且一般不会变更；
//     TimeZone 在上游发生修改但尚未重新触发登录写入前可能短暂不同步（可控的小风险）；
//     DisplayName 等更易变的展示类属性暂未纳入，以避免引入更多数据同步一致性问题。
//
// 写入与读取时机：
//   - 认证上层（auth.Authenticator）在短期登录票据或测试头解析通过后调用 Sync 按需同步最新快照；
//   - 在仅持有 username 的长期访问令牌认证中调用 GetByUsername 读取已持久化的 Profile（单租户下若尚无记录则初始化）。
//
// TODO: 未来可扩展保存 DisplayName 等更多用户资料字段，并增加可靠的数据同步机制。
// 注意：新增或调整字段时，需同步评估 auth.User 的 JSON 序列化投影（pkg/infras/account/auth/types.go 中的 userJSON）。
type Profile struct {
	ID bson.ObjectID `bson:"_id,omitempty"`
	// TenantID 所属租户（单租户模式下为 default，多租户模式下为真实租户且非空），持久化时由 store 层写入
	TenantID string `json:"-" bson:"tenantID"`
	// Username 蓝鲸用户唯一标识（bk_username），全局唯一
	Username string `bson:"username" json:"username" validate:"required"`
	// TimeZone 用户时区（IANA 时区名），认证上游未返回时为空
	TimeZone  string    `bson:"timeZone,omitempty" json:"timeZone,omitempty"`
	CreatedAt time.Time `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt" json:"updatedAt"`
}
