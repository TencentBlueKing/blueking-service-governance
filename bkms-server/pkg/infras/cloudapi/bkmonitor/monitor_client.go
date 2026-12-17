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

// Package bkmonitor api client，如：蓝鲸监控的 apm、蓝鲸监控的 metadata
package bkmonitor

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/TencentBlueKing/bk-apigateway-sdks/core/bkapi"
	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/mitchellh/mapstructure"
	"github.com/pkg/errors"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

// MonitorGatewayClient 是蓝鲸监控统一客户端实现。
type MonitorGatewayClient struct {
	*ApiClient
}

// SearchUserGroups 查询告警组列表。
func (c *MonitorGatewayClient) SearchUserGroups(
	ctx context.Context,
	req *SearchUserGroupsReq,
) ([]*UserGroup, error) {
	if err := Validate(req); err != nil {
		return nil, err
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "search_user_groups",
			Method: http.MethodPost,
			Path:   "/app/user_group/search/",
		},
		bkapi.OptSetRequestBody(req),
	))
	if err != nil {
		return nil, errors.Wrapf(err, "search user groups failed, bk_biz_ids: %v", req.BkBizIDs)
	}

	result := make([]*UserGroup, 0)
	if err = mapstructure.Decode(mapx.GetList(resp, "data"), &result); err != nil {
		return nil, errors.Wrap(err, "decode user groups failed")
	}

	return result, nil
}

// SearchUserGroupDetail 查询告警组详情。
func (c *MonitorGatewayClient) SearchUserGroupDetail(
	ctx context.Context,
	req *SearchUserGroupDetailReq,
) (*UserGroupDetail, error) {
	if err := Validate(req); err != nil {
		return nil, err
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "search_user_group_detail",
			Method: http.MethodPost,
			Path:   "/app/user_group/detail/",
		},
		bkapi.OptSetRequestBody(req),
	))
	if err != nil {
		return nil, errors.Wrapf(err, "search user group detail failed, id: %d", req.ID)
	}

	result := new(UserGroupDetail)
	if err = mapstructure.Decode(resp["data"], result); err != nil {
		return nil, errors.Wrapf(err, "decode user group detail failed, id: %d", req.ID)
	}

	return result, nil
}

// SaveUserGroup 保存（创建/更新）告警组。
func (c *MonitorGatewayClient) SaveUserGroup(ctx context.Context, req *SaveUserGroupReq) (*UserGroupDetail, error) {
	if err := Validate(req); err != nil {
		return nil, err
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "save_user_group",
			Method: http.MethodPost,
			Path:   "/app/user_group/save/",
		},
		bkapi.OptSetRequestBody(req),
		bkapi.OptSetRequestHeader(headerBkapiUserName, req.Operator),
	))
	if err != nil {
		return nil, errors.Wrapf(err, "save user group failed, bk_biz_id: %d, name: %s", req.BkBizID, req.Name)
	}

	result := new(UserGroupDetail)
	if err = mapstructure.Decode(resp["data"], result); err != nil {
		return nil, errors.Wrapf(
			err,
			"decode save user group response failed, bk_biz_id: %d, name: %s",
			req.BkBizID,
			req.Name,
		)
	}

	return result, nil
}

// CreateApmApp 创建 APM 应用。
func (c *MonitorGatewayClient) CreateApmApp(
	ctx context.Context,
	bkBizID int64,
	bcsProjectCode, envName, description, operator, workspaceID string,
) (*ApmApp, error) {
	req := NewDefaultCreateApmAppReq(bkBizID, bcsProjectCode, envName, description, operator)
	if err := req.Validate(); err != nil {
		return nil, err
	}

	if _, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "apm_create_application",
			Method: http.MethodPost,
			Path:   "/app/apm/create_application/",
		},
		bkapi.OptSetRequestBody(req),
		bkapi.OptSetRequestHeader(headerBkapiUserName, req.Operator),
	)); err != nil {
		if strings.Contains(err.Error(), "已被创建") {
			metrics.CreateEnvApmFailed(workspaceID, envName, "already_exists")
			return nil, ErrApmAppDuplicate
		}
		metrics.CreateEnvApmFailed(workspaceID, envName, "create_failed")
		return nil, errors.Wrapf(err, "create apm app failed, bk_biz_id: %d, app_name: %s", req.BkBizID, req.AppName)
	}

	result, err := c.GetApmApp(ctx, req.BkBizID, 0, req.AppName)
	if err != nil {
		metrics.CreateEnvApmFailed(workspaceID, envName, "query_after_create_failed")
		return nil, errors.Wrap(err, "get apm app after creation failed")
	}

	return result, nil
}

// GetApmApp 获取 APM 应用详情。
func (c *MonitorGatewayClient) GetApmApp(
	ctx context.Context,
	bkBizID, apmAppID int64,
	envName string,
) (*ApmApp, error) {
	req := NewGetApmAppReq(bkBizID, apmAppID, envName)
	if err := req.Validate(); err != nil {
		return nil, err
	}

	params := map[string]string{
		"bk_biz_id": cast.ToString(req.BkBizID),
	}
	if req.AppName != "" {
		params["app_name"] = req.AppName
	} else {
		params["application_id"] = cast.ToString(req.ApmAppID)
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "detail_apm_application",
			Method: http.MethodGet,
			Path:   "/app/apm/detail_apm_application/",
		},
	).SetQueryParams(params))
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.IsNotFound() {
			return nil, errors.Wrapf(ErrApmAppNotFound, "get apm app failed: %v", err)
		}
		return nil, errors.Wrapf(err, "get apm app failed, bk_biz_id: %d, app_name: %s, application_id: %d",
			req.BkBizID, req.AppName, req.ApmAppID)
	}

	result := new(ApmApp)
	if err = mapstructure.Decode(resp["data"], result); err != nil {
		return nil, errors.Wrapf(err, "decode apm app failed, envName: %s", req.AppName)
	}

	return result, nil
}

// StartApmApplication 开启 APM 应用指定类型的数据上报。
func (c *MonitorGatewayClient) StartApmApplication(
	ctx context.Context,
	req *SwitchApmApplicationReq,
) error {
	return c.switchApmApplication(ctx, req, true)
}

// StopApmApplication 关闭 APM 应用指定类型的数据上报。
func (c *MonitorGatewayClient) StopApmApplication(
	ctx context.Context,
	req *SwitchApmApplicationReq,
) error {
	return c.switchApmApplication(ctx, req, false)
}

// switchApmApplication 调用监控接口启停 APM 应用数据上报。
func (c *MonitorGatewayClient) switchApmApplication(
	ctx context.Context,
	req *SwitchApmApplicationReq,
	enabled bool,
) error {
	if err := Validate(req); err != nil {
		return err
	}

	opName, path := "apm_stop_application", "/app/apm/stop_application/"
	if enabled {
		opName, path = "apm_start_application", "/app/apm/start_application/"
	}
	params := map[string]string{
		"bk_biz_id": cast.ToString(req.BkBizID),
		"app_name":  req.AppName,
		"type":      req.Type,
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   opName,
			Method: http.MethodGet,
			Path:   path,
		},
	).SetQueryParams(params))
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.HTTPStatus >= http.StatusOK &&
			apiErr.HTTPStatus < http.StatusMultipleChoices {
			reason := cmp.Or(apiErr.Message, "operation rejected by BK-Monitor")
			return &ApmSwitchRejectedError{Type: req.Type, Enabled: enabled, Reason: reason}
		}
		return errors.Wrapf(
			err,
			"switch apm application failed, bk_biz_id: %d, app_name: %s, type: %s, enabled: %v",
			req.BkBizID,
			req.AppName,
			req.Type,
			enabled,
		)
	}

	// result 为 true 时以监控返回为准；仅当 data.success 明确为 false 且带有失败原因时才视为业务拒绝。
	if data, ok := resp["data"].(map[string]any); ok {
		if success, ok := data["success"].(bool); ok && !success {
			reason := mapx.GetStr(data, "message")
			if reason == "" {
				if msg := mapx.GetStr(resp, "message"); msg != "" && !strings.EqualFold(msg, "OK") {
					reason = msg
				}
			}
			if reason != "" {
				return &ApmSwitchRejectedError{Type: req.Type, Enabled: enabled, Reason: reason}
			}
		}
	}
	return nil
}

// GetOrCreate 创建或获取 APM 应用。
func (c *MonitorGatewayClient) GetOrCreate(
	ctx context.Context,
	bkBizID int64,
	bcsProjectCode, envName, description, operator, workspaceID string,
) (*ApmApp, error) {
	if result, err := c.GetApmApp(ctx, bkBizID, 0, envName); err == nil {
		return result, nil
	}

	return c.CreateApmApp(ctx, bkBizID, bcsProjectCode, envName, description, operator, workspaceID)
}

// ListApmApp 列出 APM 应用。
func (c *MonitorGatewayClient) ListApmApp(ctx context.Context, bkBizID int64) ([]*ApmApp, error) {
	req := NewListApmAppReq(bkBizID)
	if err := Validate(req); err != nil {
		return nil, err
	}

	params := map[string]string{
		"bk_biz_id": cast.ToString(req.BkBizID),
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "list_apm_application",
			Method: http.MethodGet,
			Path:   "/app/apm/list_apm_application/",
		},
	).SetQueryParams(params))
	if err != nil {
		return nil, errors.Wrapf(err, "list apm app failed, bk_biz_id: %d", req.BkBizID)
	}

	result := make([]*ApmApp, 0)
	if err = mapstructure.Decode(mapx.GetList(resp, "data"), &result); err != nil {
		return nil, errors.Wrapf(err, "read apm app list failed, bk_biz_id: %d", req.BkBizID)
	}

	return result, nil
}

// UpdateApmServiceConfig 更新 APM 服务配置（增量绑定容器负载/蓝盾流水线）。
func (c *MonitorGatewayClient) UpdateApmServiceConfig(
	ctx context.Context,
	req *UpdateApmServiceConfigReq,
) error {
	if err := Validate(req); err != nil {
		return err
	}

	if _, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "apm_update_service_config",
			Method: http.MethodPost,
			Path:   "/app/apm/service/update_service_config/",
		},
		bkapi.OptSetRequestBody(req),
	)); err != nil {
		return errors.Wrapf(
			err,
			"update apm service config failed, bk_biz_id: %d, app_name: %s, service_name: %s",
			req.BkBizID,
			req.AppName,
			req.ServiceName,
		)
	}

	return nil
}

// GetMetadataSpaceDetail 获取空间详情。
func (c *MonitorGatewayClient) GetMetadataSpaceDetail(ctx context.Context, bcsProjectCode string) (*Space, error) {
	params := map[string]string{
		"space_uid": fmt.Sprintf(SpaceUIDFormat, bcsProjectCode),
	}
	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "metadata_get_space_detail",
			Method: http.MethodGet,
			Path:   "/app/metadata/get_space_detail/",
		},
	).SetQueryParams(params))
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.IsNotFound() {
			return nil, errors.Wrapf(ErrSpaceNotFound, "get metadata space detail failed: %v", err)
		}
		return nil, errors.Wrapf(err, "get metadata space detail of %s", params["space_uid"])
	}

	space := new(Space)
	if err = mapstructure.Decode(resp["data"], space); err != nil {
		return nil, errors.Wrapf(err, "get metadata space detail failed: %v", err)
	}

	if space.ID > 0 {
		space.ID = -space.ID
	}
	return space, nil
}

// SetBkmsSpaceStatus 设置 BKMS 空间启停状态。
//
// 监控只接受 ID 以 bkms- 开头的 bkci 类型空间，且不校验当前状态，重复设置同一状态不会报错
func (c *MonitorGatewayClient) SetBkmsSpaceStatus(ctx context.Context, bcsProjectCode, status string) error {
	spaceUID := fmt.Sprintf(SpaceUIDFormat, bcsProjectCode)
	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "metadata_set_bkms_space_status",
			Method: http.MethodPost,
			Path:   "/app/metadata/set_bkms_space_status/",
		},
		bkapi.OptSetRequestBody(map[string]string{"space_uid": spaceUID, "status": status}),
	))
	if err != nil {
		return errors.Wrapf(err, "set space %s status to %s", spaceUID, status)
	}

	if got := mapx.GetStr(resp, "data.status"); got != status {
		return errors.Errorf("set space %s status to %s, but got %s", spaceUID, status, got)
	}
	return nil
}

// TimeSeriesUnifyQuery 统一时序数据查询。
func (c *MonitorGatewayClient) TimeSeriesUnifyQuery(
	ctx context.Context, req *TimeSeriesUnifyQueryReq,
) (*TimeSeriesUnifyQueryResp, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	resp, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "time_series_unify_query",
			Method: http.MethodPost,
			Path:   "/app/data_query/time_series_unify_query/",
		},
		bkapi.OptSetRequestBody(req),
	))
	if err != nil {
		return nil, errors.Wrap(err, "time series unify query failed")
	}

	result := new(TimeSeriesUnifyQueryResp)
	if err = mapstructure.Decode(resp["data"], result); err != nil {
		return nil, errors.Wrap(err, "decode time series unify query response failed")
	}

	return result, nil
}

// DeleteUserGroup 删除告警组。
func (c *MonitorGatewayClient) DeleteUserGroup(ctx context.Context, req *DeleteUserGroupReq) error {
	if err := Validate(req); err != nil {
		return err
	}

	_, err := c.handleOperation(ctx, c.NewOperation(
		bkapi.OperationConfig{
			Name:   "delete_user_group",
			Method: http.MethodPost,
			Path:   "/app/user_group/delete/",
		},
		bkapi.OptSetRequestBody(req),
		bkapi.OptSetRequestHeader(headerBkapiUserName, req.Operator),
	))
	if err != nil {
		return errors.Wrapf(err, "delete user groups failed, bk_biz_ids: %v, ids: %v", req.BkBizIDs, req.IDs)
	}
	return nil
}
