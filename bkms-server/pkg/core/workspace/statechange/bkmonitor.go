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
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkmonitorapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
)

// bkmonitorSpace 监控空间，监控接口以容器项目 Code 而非空间 ID 定位空间
type bkmonitorSpace struct {
	spaceID        string
	bcsProjectCode string
}

// newBkmonitorSpace 监控空间与容器项目一一对应，空间激活后才写入监控项目 ID
func newBkmonitorSpace(sys workspace.BkSystems) (platformResource, bool) {
	return bkmonitorSpace{spaceID: sys.BkMonitorProjectID, bcsProjectCode: sys.BkBCSProjectCode},
		sys.BkBCSProjectCode != "" && sys.BkMonitorProjectID != ""
}

func (s bkmonitorSpace) system() BkSystem { return BkSystemBKMonitor }

func (s bkmonitorSpace) id() string { return s.spaceID }

// blockedReason 监控平台限制只能启停 bkms 创建的监控空间
func (s bkmonitorSpace) blockedReason() BkSystemResourceBlockedReason {
	if !strings.HasPrefix(s.bcsProjectCode, bkmonitorapi.BkmsSpaceIDPrefix) {
		return BkSystemResourceUnsupported
	}
	return ""
}

// get 查询监控空间。监控接口只做应用鉴权，不区分用户的管理权限
func (s bkmonitorSpace) get(ctx context.Context) (platformResourceInfo, error) {
	client, err := bkmonitorapi.NewMonitorClient(auth.MustGetUser(ctx).ID)
	if err != nil {
		return platformResourceInfo{}, errors.Wrap(err, "create bkmonitor client")
	}
	space, err := client.GetMetadataSpaceDetail(ctx, s.bcsProjectCode)
	if err != nil {
		return platformResourceInfo{}, errors.Wrapf(err, "get bkmonitor space of %s", s.bcsProjectCode)
	}
	return platformResourceInfo{
		name:    space.SpaceName,
		enabled: lo.ToPtr(space.Status != bkmonitorapi.SpaceStatusDisabled),
	}, nil
}

func (s bkmonitorSpace) updateEnabledState(ctx context.Context, enabled bool) error {
	client, err := bkmonitorapi.NewMonitorClient(auth.MustGetUser(ctx).ID)
	if err != nil {
		return errors.Wrap(err, "create bkmonitor client")
	}
	status := lo.Ternary[string](enabled, bkmonitorapi.SpaceStatusNormal, bkmonitorapi.SpaceStatusDisabled)
	if err = client.SetBkmsSpaceStatus(ctx, s.bcsProjectCode, status); err != nil {
		return errors.Wrapf(err, "set bkmonitor space of %s to %s", s.bcsProjectCode, status)
	}
	return nil
}

func (s bkmonitorSpace) classifyError(err error) platformFailure {
	var apiErr *bkmonitorapi.APIError
	if errors.As(err, &apiErr) {
		reason := BkSystemResourceFailureUnknown
		switch {
		case apiErr.IsNotFound(), apiErr.HTTPStatus == http.StatusNotFound:
			reason = BkSystemResourceFailureNotFound
		case apiErr.HTTPStatus == http.StatusTooManyRequests, apiErr.HTTPStatus >= http.StatusInternalServerError:
			reason = BkSystemResourceFailureUnavailable
		// 监控接口只做应用鉴权，401/403 说明 BKMS 应用未获授权，用户无法自行处理
		case apiErr.HTTPStatus == http.StatusUnauthorized, apiErr.HTTPStatus == http.StatusForbidden:
			reason = BkSystemResourceFailureUnknown
		}
		return platformFailure{
			reason:    reason,
			detail:    cmp.Or(apiErr.Message, err.Error()),
			requestID: apiErr.RequestID,
		}
	}
	if errors.Is(err, bkmonitorapi.ErrSpaceNotFound) {
		return platformFailure{reason: BkSystemResourceFailureNotFound, detail: err.Error()}
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) {
		return platformFailure{reason: BkSystemResourceFailureUnavailable, detail: err.Error()}
	}
	return platformFailure{reason: BkSystemResourceFailureUnknown, detail: err.Error()}
}
