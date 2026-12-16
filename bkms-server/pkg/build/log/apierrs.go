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

package log

import (
	"net/http"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkciapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
)

// NoPermissionRule 把蓝盾 HTTP 403 或业务 status=403 映射为 NO_PERMISSION，
// 避免下载接口把「禁止访问」错误信封当成日志附件返回。
func NoPermissionRule() bkerrs.Rule {
	return bkerrs.WhenAs(func(err error, apiErr *bkciapi.APIError) *bkerrs.Error {
		if apiErr.HTTPStatus != http.StatusForbidden && apiErr.Status != http.StatusForbidden {
			return nil
		}
		return bkerrs.Wrap(
			err,
			bkerrs.ErrCodeNoPermission,
			i18n.Msg("no permission to download build logs"),
		)
	})
}
