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
	"encoding/json"
	"net/http"

	"github.com/pkg/errors"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
)

// HeaderUserResolver 从开发测试专用请求头（X-Bk-Authed-User-Info）解析原始用户数据。
// 仅在 AllowSetUserInHeader 开启时装配启用；请求头缺失或内容不合法时返回 matched=false，继续走常规认证解析器。
type HeaderUserResolver struct{}

// NewHeaderUserResolver 创建基于开发测试请求头的用户解析器。
func NewHeaderUserResolver() *HeaderUserResolver {
	return &HeaderUserResolver{}
}

// Resolve 从请求头解析测试用户数据。
func (r *HeaderUserResolver) Resolve(ctx context.Context, req *http.Request) (ResolvedUser, bool, error) {
	if req.Header.Get(BKAuthKey) == "" {
		return ResolvedUser{}, false, nil
	}
	resolved, err := parseHeaderUser(req)
	if err != nil {
		// 测试请求头格式不合法时打印告警并视为未命中，回退走常规认证解析器
		log.Warnf(ctx, "invalid debug auth header, fallback to normal auth: %v", err)
		return ResolvedUser{}, false, nil
	}
	return resolved, true, nil
}

// headerUserInfo 保存来自于请求头的用户信息，仅供本地开发与自动化测试环境使用。
type headerUserInfo struct {
	UserID   string `json:"userId"`
	TenantID string `json:"tenantId"`
	TimeZone string `json:"timeZone"`
}

func parseHeaderUser(request *http.Request) (ResolvedUser, error) {
	rawUserInfo := request.Header.Get(BKAuthKey)
	if rawUserInfo == "" {
		return ResolvedUser{}, errors.Errorf("%s header is empty", BKAuthKey)
	}
	var userInfo headerUserInfo
	if err := json.Unmarshal([]byte(rawUserInfo), &userInfo); err != nil {
		return ResolvedUser{}, errors.Wrapf(err, "unmarshal %s header", BKAuthKey)
	}
	if userInfo.UserID == "" {
		return ResolvedUser{}, errors.Errorf("%s header does not contain an authenticated user", BKAuthKey)
	}

	var cred UserCredential
	rawCredential := request.Header.Get(BKCredentialKey)
	if rawCredential != "" {
		if err := json.Unmarshal([]byte(rawCredential), &cred); err != nil {
			return ResolvedUser{}, errors.Wrapf(err, "unmarshal %s header", BKCredentialKey)
		}
	}
	return ResolvedUser{
		Username: userInfo.UserID,
		TenantID: userInfo.TenantID,
		TimeZone: userInfo.TimeZone,
		Cred:     cred,
	}, nil
}
