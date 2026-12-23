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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/TencentBlueKing/bk-apigateway-sdks/core/bkapi"
	"github.com/TencentBlueKing/bk-apigateway-sdks/core/define"
	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/pkg/errors"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/httpresp"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/apm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

const (
	gatewayName = "bk-monitor"
	// headerBkapiUserName 蓝鲸 API 网关用户名请求头
	headerBkapiUserName = "X-Bkapi-User-Name"
)

// MonitorClient 蓝鲸监控统一客户端接口。
type MonitorClient interface {
	// CreateApmApp 创建 APM 应用
	CreateApmApp(
		ctx context.Context,
		bkBizID int64,
		bcsProjectCode, envName, description, operator, workspaceID string,
	) (*ApmApp, error)
	// GetApmApp 获取 APM 应用详情
	GetApmApp(ctx context.Context, bkBizID, apmAppID int64, envName string) (*ApmApp, error)
	// StartApmApplication 开启 APM 应用指定类型的数据上报
	StartApmApplication(ctx context.Context, req *SwitchApmApplicationReq) error
	// StopApmApplication 关闭 APM 应用指定类型的数据上报
	StopApmApplication(ctx context.Context, req *SwitchApmApplicationReq) error
	// GetOrCreate 创建或获取 APM 应用
	GetOrCreate(
		ctx context.Context,
		bkBizID int64,
		bcsProjectCode, envName, description, operator, workspaceID string,
	) (*ApmApp, error)
	// ListApmApp 列出 APM 应用
	ListApmApp(ctx context.Context, bkBizID int64) ([]*ApmApp, error)
	// UpdateApmServiceConfig 更新 APM 服务配置（增量绑定容器负载/蓝盾流水线）
	UpdateApmServiceConfig(ctx context.Context, req *UpdateApmServiceConfigReq) error
	// GetMetadataSpaceDetail 获取空间详情；空间不存在时返回 ErrSpaceNotFound
	GetMetadataSpaceDetail(ctx context.Context, bcsProjectCode string) (*Space, error)
	// SetBkmsSpaceStatus 设置 BKMS 空间启停状态，仅支持 ID 以 bkms- 开头的 bkci 类型空间
	SetBkmsSpaceStatus(ctx context.Context, bcsProjectCode, status string) error
	// SearchUserGroups 查询告警组列表
	SearchUserGroups(ctx context.Context, req *SearchUserGroupsReq) ([]*UserGroup, error)
	// SearchUserGroupDetail 查询告警组详情
	SearchUserGroupDetail(ctx context.Context, req *SearchUserGroupDetailReq) (*UserGroupDetail, error)
	// SaveUserGroup 保存（创建/更新）告警组
	SaveUserGroup(ctx context.Context, req *SaveUserGroupReq) (*UserGroupDetail, error)
	// TimeSeriesUnifyQuery 统一时序数据查询
	TimeSeriesUnifyQuery(ctx context.Context, req *TimeSeriesUnifyQueryReq) (*TimeSeriesUnifyQueryResp, error)
	// DeleteUserGroup 删除告警组
	DeleteUserGroup(ctx context.Context, req *DeleteUserGroupReq) error
	// SearchAlarmStrategy 查询告警策略列表
	SearchAlarmStrategy(ctx context.Context, req *SearchAlarmStrategyReq) (*SearchAlarmStrategyResp, error)
	// SaveAlarmStrategy 创建或更新告警策略
	SaveAlarmStrategy(ctx context.Context, req *SaveAlarmStrategyReq) (*SaveAlarmStrategyResp, error)
	// SwitchAlarmStrategy 批量启停告警策略
	SwitchAlarmStrategy(ctx context.Context, req *SwitchAlarmStrategyReq) error
	// DeleteAlarmStrategy 批量删除告警策略
	DeleteAlarmStrategy(ctx context.Context, req *DeleteAlarmStrategyReq) error
	// SearchAlert 查询告警事件列表
	SearchAlert(ctx context.Context, req *SearchAlertReq) (*SearchAlertResp, error)
	// GetAlertDetail 查询告警详情
	GetAlertDetail(ctx context.Context, req *AlertDetailReq) (map[string]any, error)
	// GetDashboardDirectoryTree 获取蓝鲸监控仪表盘数据
	GetDashboardDirectoryTree(ctx context.Context, bkBizID int64) ([]*DashboardDirectoryNode, error)
	// GetDashboardDetail 获取仪表盘详情
	GetDashboardDetail(ctx context.Context, bkBizID int64, dashboardUID string) (*DashboardDetail, error)
}

// ApiClient 蓝鲸监控 API 客户端
type ApiClient struct {
	define.BkApiClient
}

var _ MonitorClient = (*MonitorGatewayClient)(nil)

// NewMonitorClient 创建蓝鲸监控统一客户端。
func NewMonitorClient(operator string) (MonitorClient, error) {
	if config.G.Development.UseStubBkMonitor {
		log.InfoNoContext("use stub bkmonitor client according to config")
		return NewStub(operator), nil
	}

	client, err := newAPIClient(operator, config.G.BkMonitor.GatewayEndpoint)
	if err != nil {
		return nil, err
	}
	return &MonitorGatewayClient{ApiClient: client}, nil
}

// generateAuthInfo 生成鉴权信息
func generateAuthInfo() (string, error) {
	authorization, err := json.Marshal(map[string]string{
		"bk_app_code":   config.G.BkApp.Code,
		"bk_app_secret": config.G.BkApp.Secret,
	})
	if err != nil {
		return "", err
	}
	return string(authorization), nil
}

func newAPIClient(operator, endpoint string) (*ApiClient, error) {
	authInfo, err := generateAuthInfo()
	if err != nil {
		return nil, errors.Wrap(err, "failed to generate auth info")
	}
	client, err := bkapi.NewBkApiClient("", buildClientConfig(endpoint, operator, authInfo))
	if err != nil {
		return nil, errors.Wrapf(err, "failed to create %s api client", gatewayName)
	}
	return &ApiClient{BkApiClient: client}, nil
}

// buildClientConfig 构建客户端配置
func buildClientConfig(endpoint, operator, authInfo string) bkapi.ClientConfig {
	return bkapi.ClientConfig{
		Endpoint: endpoint,
		ClientOptions: []define.BkApiClientOption{
			bkapi.OptSetRequestHeader("x-bkapi-authorization", authInfo),
			bkapi.OptSetRequestHeader("X-Bkapi-User-Name", operator),
			tenant.OptBkApiTenantHeader(),
			bkapi.OptJsonResultProvider(),
			bkapi.OptJsonBodyProvider(),
			bkapi.OptTimeout(60 * time.Second),
		},
	}
}

// handleOperation 发起请求并检查结果，返回响应数据 & 错误
func (c *ApiClient) handleOperation(
	ctx context.Context, op define.Operation,
) (result map[string]any, err error) {
	started := time.Now()
	defer metrics.ClientRequest(gatewayName, op.FullName(), started, &err)

	ctx, span := apm.StartClientSpan(ctx, gatewayName, op.FullName())
	resp, err := op.SetContext(ctx).SetResult(&result).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, errors.Wrap(err, "api request failed")
	}
	defer resp.Body.Close()

	apiErr := &APIError{
		OpName:     op.FullName(),
		HTTPStatus: resp.StatusCode,
		Code:       cast.ToInt64(mapx.Get(result, "code", 0)),
		Message:    mapx.GetStr(result, "message"),
		RequestID: cmp.Or(
			resp.Header.Get(bkapiRequestIDHeader), mapx.GetStr(result, "request_id"), mapx.GetStr(result, "requestID"),
		),
	}
	if !httpresp.IsSuccess(resp) {
		errMsg, _ := io.ReadAll(resp.Body)
		apiErr.Message = cmp.Or(apiErr.Message, string(errMsg))
		return nil, apiErr
	}
	if !mapx.GetBool(result, "result") {
		return nil, apiErr
	}
	return result, nil
}

// bkapiRequestIDHeader 蓝鲸 API 网关返回的请求 ID 响应头
const bkapiRequestIDHeader = "X-Bkapi-Request-Id"

// APIError 蓝鲸监控 API 调用返回的错误（HTTP 非 2xx，或响应 result 为 false）
type APIError struct {
	// OpName 网关资源名
	OpName string
	// HTTPStatus HTTP 状态码
	HTTPStatus int
	// Code 监控返回的错误码
	Code int64
	// Message 监控或网关返回的原始错误信息
	Message string
	// RequestID 网关请求 ID
	RequestID string
}

func (e *APIError) Error() string {
	if e.HTTPStatus < http.StatusOK || e.HTTPStatus >= http.StatusMultipleChoices {
		return fmt.Sprintf("call %s api %s failed, http code: %d, err: %s",
			gatewayName, e.OpName, e.HTTPStatus, e.Message)
	}
	return fmt.Sprintf("api error, code: %d, message: %s, request_id: %s", e.Code, e.Message, e.RequestID)
}

// IsNotFound 判断错误是否为监控侧资源不存在（HTTP 404 或错误码 404）
func (e *APIError) IsNotFound() bool {
	return e.HTTPStatus == http.StatusNotFound || e.Code == http.StatusNotFound
}
