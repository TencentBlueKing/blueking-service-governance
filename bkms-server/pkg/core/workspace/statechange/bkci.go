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

package statechange

import (
	"cmp"
	"context"
	"net"
	"net/http"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkciapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
)

// bkciProject 蓝盾项目
type bkciProject struct {
	code string
}

func newBkciProject(sys workspace.BkSystems) (platformResource, bool) {
	return bkciProject{code: sys.BkCIProjectID}, sys.BkCIProjectID != ""
}

func (p bkciProject) system() BkSystem { return BkSystemBKCI }

func (p bkciProject) id() string { return p.code }

func (p bkciProject) blockedReason() LinkedSystemResBlockedReason { return "" }

func (p bkciProject) get(ctx context.Context) (platformResourceInfo, error) {
	client, err := bkciapi.New(auth.MustGetUser(ctx))
	if err != nil {
		return platformResourceInfo{}, errors.Wrap(err, "create bkci client")
	}
	proj, err := client.GetProject(ctx, p.code)
	if err != nil {
		return platformResourceInfo{}, errors.Wrapf(err, "get bkci project %s", p.code)
	}
	// 蓝盾项目详情接口的 managePermission 尚未启用，不能据此判断管理权限，无权限时由启停接口报错
	return platformResourceInfo{name: proj.Name, enabled: proj.Enabled}, nil
}

// updateEnabledState 启用或停用蓝盾项目，蓝盾停用项目时会同时停用同名制品库项目
func (p bkciProject) updateEnabledState(ctx context.Context, enabled bool) error {
	client, err := bkciapi.New(auth.MustGetUser(ctx))
	if err != nil {
		return errors.Wrap(err, "create bkci client")
	}
	if err = client.SetProjectEnabled(ctx, p.code, enabled); err != nil {
		return errors.Wrapf(err, "set bkci project %s enabled=%t", p.code, enabled)
	}
	return nil
}

// classifyError 将 BKCI 返回的错误归类为统一的关联资源失败原因。
func (p bkciProject) classifyError(err error) platformFailure {
	var apiErr *bkciapi.APIError
	if errors.As(err, &apiErr) {
		reason := LinkedSystemResFailureUnknown
		switch {
		case apiErr.HTTPStatus == http.StatusUnauthorized, apiErr.HTTPStatus == http.StatusForbidden:
			reason = LinkedSystemResFailurePermission
		case apiErr.HTTPStatus == http.StatusNotFound, apiErr.Status == bkciapi.ProjectNotExistStatus:
			reason = LinkedSystemResFailureNotFound
		case apiErr.HTTPStatus == http.StatusTooManyRequests, apiErr.HTTPStatus >= http.StatusInternalServerError:
			reason = LinkedSystemResFailureUnavailable
		}
		return platformFailure{
			reason:    reason,
			detail:    cmp.Or(apiErr.Message, err.Error()),
			requestID: apiErr.RequestID,
		}
	}
	if errors.Is(err, bkciapi.ObjectNotFound) {
		return platformFailure{reason: LinkedSystemResFailureNotFound, detail: err.Error()}
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) {
		return platformFailure{reason: LinkedSystemResFailureUnavailable, detail: err.Error()}
	}
	return platformFailure{reason: LinkedSystemResFailureUnknown, detail: err.Error()}
}
