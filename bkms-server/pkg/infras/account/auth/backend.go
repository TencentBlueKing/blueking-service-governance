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

// Package auth 定义了认证所使用的后端接口类型，可支持 bk_ticket、bk_token 等多种认证方式
package auth

import (
	"context"
	"net/http"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth/backends"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
)

// AuthBackend 是短期登录票据（bk_ticket / bk_token）认证后端接口。
type AuthBackend interface {
	// GetLoginUrl 方法获取登录地址
	GetLoginUrl() string

	// GetUserCredential 方法尝试从当前请求中获取用户票据，返回票据内容
	GetUserCredential(request *http.Request) string

	// GetUserInfo 方法通过票据获取用户信息
	GetUserInfo(ctx context.Context, userCred string) (*backends.UserInfo, error)
}

// getBackend 根据配置创建短期登录票据认证后端实例。
func getBackend(cfg Config) (AuthBackend, string, error) {
	switch cfg.BackendType {
	case config.AuthBackendBkTicket:
		if cfg.EnableMultiTenantMode {
			return nil, "", errors.Errorf(
				"auth backend %q does not return user tenant and cannot be used in multi-tenant mode",
				config.AuthBackendBkTicket,
			)
		}
		return backends.NewBkTicketAuthBackend(cfg.LoginURL), config.AuthBackendBkTicket, nil
	case config.AuthBackendBkToken, "":
		// 多租户模式下 bk-login 仅开放网关 v3 userinfo 且必须返回所属租户，自动使用网关认证后端
		if cfg.EnableBkLoginUserinfoAuth || cfg.EnableMultiTenantMode {
			backend, err := backends.NewBkTokenApigwAuthBackend(
				cfg.BkApiUrlTmpl, cfg.BkLoginStage, cfg.BkAppCode, cfg.BkAppSecret, cfg.LoginURL,
			)
			if err != nil {
				return nil, "", errors.Wrap(err, "new bk-token apigw auth backend")
			}
			return backend, config.AuthBackendBkToken, nil
		}
		return backends.NewBkTokenAuthBackend(cfg.LoginURL), config.AuthBackendBkToken, nil
	default:
		return backends.NewBkTokenAuthBackend(cfg.LoginURL), config.AuthBackendBkToken, nil
	}
}

// newTokenClient 根据认证配置创建长期访问令牌（access_token）客户端。
func newTokenClient(ctx context.Context, cfg Config, backendType string) usertoken.TokenClient {
	return usertoken.NewTokenClient(
		ctx,
		config.AccountConfig{
			AuthBaseURL: cfg.AuthBaseURL,
			BackendType: backendType,
			SSMBaseURL:  cfg.SSMBaseURL,
		},
		config.BkAppConfig{
			Code:   cfg.BkAppCode,
			Secret: cfg.BkAppSecret,
		},
	)
}
