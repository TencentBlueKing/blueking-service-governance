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

// Package platformaccount 提供按租户配置的平台级虚拟账号身份，用于在 BKMS 完成鉴权后调用外部系统
package platformaccount

import (
	"context"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

// Get 返回 ctx 所属租户的虚拟账号身份；未启用、ctx 缺少租户或该租户未配置虚拟账号时 ok 为 false。
// ctx 缺少租户时不回落到 default，避免漏挂租户中间件或跨租户路径静默用错账号。
func Get(ctx context.Context) (auth.User, bool) {
	// 配置加载前 config.G 为空
	if config.G == nil {
		return auth.User{}, false
	}
	tenantID, ok := tenant.GetTenantID(ctx)
	if !ok {
		return auth.User{}, false
	}
	acc, ok := config.G.PlatformAccount.AccountForTenant(tenantID)
	if !ok {
		return auth.User{}, false
	}
	return auth.NewUser(
		userprofile.Profile{Username: acc.Username, TenantID: tenantID},
		auth.UserCredential{AccessToken: acc.AccessToken},
	), true
}

// GetCaller 获取调用外部系统使用的身份：当前租户已配置虚拟账号时返回虚拟账号，否则回退为当前登录用户
func GetCaller(ctx context.Context) (auth.User, error) {
	if account, ok := Get(ctx); ok {
		return account, nil
	}
	return auth.GetUser(ctx)
}

// MustGetCaller 获取调用外部系统使用的身份，如果失败则 panic
func MustGetCaller(ctx context.Context) auth.User {
	if account, ok := Get(ctx); ok {
		return account
	}
	return auth.MustGetUser(ctx)
}
