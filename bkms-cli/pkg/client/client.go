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

// Package client provides API call for bkms-cli
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/constant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/deviceid"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/version"
)

const (
	// DefaultListAppConfigFileVersionsPageSize 获取应用配置文件版本时的每页默认数量。
	DefaultListAppConfigFileVersionsPageSize = 100
	// DefaultListAppInstancesPageSize 获取应用实例列表时的每页默认数量。
	DefaultListAppInstancesPageSize = 100
	// bizRequestTimeout 正常请求的超时时间
	bizRequestTimeout = 30 * time.Second
	// writeRequestTimeout 非幂等写请求的超时时间
	writeRequestTimeout = 30 * time.Second
	// downloadRequestTimeout 日志下载请求的超时时间（下载上限 30MB）
	downloadRequestTimeout = 10 * time.Minute
	// eventsRequestTimeout 事件查询请求的超时时间（后端需列出环境全部 Pod 并调用 BCS API，较慢）
	eventsRequestTimeout = 60 * time.Second

	// headerDeviceID 上报设备 ID 的请求头，bkms-server 据此统计 CLI 使用情况
	headerDeviceID = "X-Bkms-Device-Id"
	// headerTraceID bkms-server 在响应中返回的 trace id
	headerTraceID = "X-Trace-Id"
)

// 接口兼容性断言
var _ Client = new(SvcBasedClient)

// ErrTokenExpiredOrInvalid Token 过期或无效
var ErrTokenExpiredOrInvalid = errors.New("access token expired or invalid")

// SvcBasedClient 调用 bkms 服务的客户端
type SvcBasedClient struct {
	cli     *resty.Client
	authCli *resty.Client
	// noRetryCli 用于非幂等写请求：不自动重试，避免请求被重复提交
	noRetryCli *resty.Client
	// downloadCli 用于日志下载等大响应流式请求：超时更长且不自动重试
	downloadCli *resty.Client
	// eventsCli 用于事件查询
	eventsCli *resty.Client
}

// New 新建 SvcBasedClient 实例
func New() Client {
	// 使用连接池
	transport := &http.Transport{
		MaxIdleConns:        5,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	}

	bizCli := withBizRetry(newRestyClient(transport, bizRequestTimeout)).SetHeaders(bizHeaders())

	// 用于 ValidateAccessToken / ExchangeBkTicketForToken 等登录前的鉴权操作
	authCli := newRestyClient(transport, 10*time.Second)

	noRetryCli := newRestyClient(transport, writeRequestTimeout).SetHeaders(bizHeaders())

	downloadCli := newRestyClient(transport, downloadRequestTimeout).SetHeaders(bizHeaders())

	eventsCli := withBizRetry(newRestyClient(transport, eventsRequestTimeout)).SetHeaders(bizHeaders())

	return &SvcBasedClient{
		cli:         bizCli,
		authCli:     authCli,
		noRetryCli:  noRetryCli,
		downloadCli: downloadCli,
		eventsCli:   eventsCli,
	}
}

// withBizRetry 为 resty client 配置与默认业务请求一致的重试策略
func withBizRetry(cli *resty.Client) *resty.Client {
	return cli.
		SetRetryCount(2).
		SetRetryWaitTime(5 * time.Second).
		SetRetryMaxWaitTime(10 * time.Second).
		AddRetryCondition(
			func(response *resty.Response, err error) bool {
				if response == nil {
					return false
				}
				// Retry on 5xx status codes
				// fixme err 读取
				return response.StatusCode() >= http.StatusInternalServerError
			},
		)
}

// newRestyClient 创建访问 bkms-server 的 resty client，设置公共请求头与响应日志
func newRestyClient(transport http.RoundTripper, timeout time.Duration) *resty.Client {
	cli := resty.New().
		SetTransport(transport).
		SetBaseURL(config.G.BkmsBaseURL).
		SetTimeout(timeout).
		SetHeader("User-Agent", version.UserAgent()).
		SetLogger(restySlogLogger{}).
		OnAfterResponse(logResponse)
	if deviceID := deviceid.Get(); deviceID != "" {
		cli.SetHeader(headerDeviceID, deviceID)
	}
	return cli
}

// bizHeaders 业务请求头
func bizHeaders() map[string]string {
	return map[string]string{
		"Content-Type":  "application/json",
		"Authorization": fmt.Sprintf("Bearer %s", config.G.AccessToken),
	}
}

// ValidateAccessToken 通过 AccessToken 获取用户名信息
//
// token 放在 Authorization 请求头中传递，不放在 URL 查询参数里，避免 token 进入网关、代理的访问日志。
func (c *SvcBasedClient) ValidateAccessToken(accessToken string) (string, error) {
	resp, err := c.authCli.R().
		SetAuthToken(accessToken).
		Get("/user_token/validate")
	if err != nil {
		return "", errors.Wrap(err, "failed to connect bkms server, please check your network")
	}
	if resp.StatusCode() != http.StatusOK {
		return "", formatAPIError(resp, "validate access token")
	}
	result := map[string]any{}
	if err = json.Unmarshal(resp.Body(), &result); err != nil {
		return "", errors.Errorf("validate access token failed: unexpected response format: %s",
			truncateBody(resp.Body()))
	}

	username := mapx.GetStr(result, "username")
	if username == "" {
		return "", ErrTokenExpiredOrInvalid
	}
	return username, nil
}

// ExchangeBkTicketForToken 使用 bk_ticket 兑换 access_token
func (c *SvcBasedClient) ExchangeBkTicketForToken(username, bkTicket string) (string, error) {
	resp, err := c.authCli.R().
		SetCookie(&http.Cookie{Name: "bk_uid", Value: username}).
		SetCookie(&http.Cookie{Name: "bk_ticket", Value: bkTicket}).
		Get("/user_token/token")
	if err != nil {
		return "", errors.Wrap(err, "failed to connect bkms server, please check your network")
	}
	if resp.StatusCode() != http.StatusOK {
		return "", formatAPIError(resp, "exchange bk_ticket")
	}
	result := map[string]any{}
	if err = json.Unmarshal(resp.Body(), &result); err != nil {
		return "", errors.Errorf("exchange bk_ticket failed: unexpected response format: %s",
			truncateBody(resp.Body()))
	}

	token := mapx.GetStr(result, "access_token")
	if token == "" {
		return "", errors.New("access_token not found in response")
	}
	return token, nil
}

// DevModePublishPreflight 开发模式 Publish 预检，获取 publish 所需的全部上下文信息
func (c *SvcBasedClient) DevModePublishPreflight(
	ctx context.Context,
	appID, envName string,
	instanceIDs []string,
	publishAll bool,
) (*DevModePreflightData, error) {
	var respData DevModePreflightRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/devmode/%s/envs/%s/preflight",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		"instanceIDs": instanceIDs,
		"publishAll":  publishAll,
	}

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return nil, errors.Wrap(err, "publish preflight request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "publish preflight")
	}
	if respData.Data == nil {
		return nil, errors.New("devmode publish preflight returned empty data")
	}

	return respData.Data, nil
}

// ReportDevModePublish 上报开发模式发布结果
func (c *SvcBasedClient) ReportDevModePublish(
	ctx context.Context,
	appID, envName string,
	opts DevModePublishReportOptions,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/devmode/%s/envs/%s/publish-records",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(opts).Post(path)
	if err != nil {
		return errors.Wrap(err, "report devmode publish request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "report devmode publish")
	}

	return nil
}

// RestartDevModeProcesses 开发模式进程重启（异步接口，受理后立即返回；不自动重试）
func (c *SvcBasedClient) RestartDevModeProcesses(
	ctx context.Context,
	appID string,
	opts DevModeRestartOptions,
) (*DevModeRestartData, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/devmode/%s/restart", url.PathEscape(appID))

	var respData DevModeRestartRespData
	resp, err := c.noRetryCli.R().SetContext(ctx).SetBody(opts).SetResult(&respData).Post(path)
	if err != nil {
		return nil, errors.Wrap(err, "restart devmode processes request failed")
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusAccepted {
		return nil, formatAPIError(resp, "restart devmode processes")
	}
	if respData.Data == nil {
		return nil, errors.New("restart devmode processes returned empty data")
	}

	return respData.Data, nil
}

// ListDevModePublishRecords 获取开发模式发布记录列表
func (c *SvcBasedClient) ListDevModePublishRecords(
	ctx context.Context,
	appID string, query DevModePublishRecordsQuery,
) ([]DevModePublishRecord, int64, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/devmode/%s/publish-records", url.PathEscape(appID))
	// 切片参数使用重复 query 参数（?statuses=pending&statuses=running）
	params := url.Values{}
	params.Set("keyword", query.Keyword)
	params.Set("page", strconv.FormatInt(query.Page, 10))
	params.Set("pageSize", strconv.FormatInt(query.PageSize, 10))
	for key, values := range map[string][]string{
		"envNames":  query.EnvNames,
		"envTypes":  query.EnvTypes,
		"recordIDs": query.RecordIDs,
		"statuses":  query.Statuses,
	} {
		for _, value := range values {
			params.Add(key, value)
		}
	}

	var respData DevModePublishRecordsResp
	resp, err := c.cli.R().SetContext(ctx).SetQueryParamsFromValues(params).SetResult(&respData).Get(path)
	if err != nil {
		return nil, 0, errors.Wrap(err, "list devmode publish records request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, 0, formatAPIError(resp, "list devmode publish records")
	}

	return respData.Data.Results, parseRecordCount(respData.Data.Count), nil
}

// parseRecordCount 解析记录总数（服务端以字符串返回大整数）
func parseRecordCount(raw string) int64 {
	count, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return count
}

// ListWorkspaces 获取工作空间列表
func (c *SvcBasedClient) ListWorkspaces(ctx context.Context, keyword string) ([]Workspace, error) {
	var respData ListWorkspacesRespData
	path := "/bkms/v1/bkms-server/workspaces"

	resp, err := c.cli.R().SetContext(ctx).SetQueryParam("keyword", keyword).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list workspaces")
	}

	return respData.Data, nil
}

// GetWorkspace 获取工作空间详情
func (c *SvcBasedClient) GetWorkspace(ctx context.Context, id string) (*Workspace, error) {
	var respData GetWorkspaceRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s", url.PathEscape(id))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get workspace")
	}

	return &respData.Data, nil
}

// ListEnvs 获取环境列表
func (c *SvcBasedClient) ListEnvs(ctx context.Context, workspaceID string) ([]Env, error) {
	var respData ListEnvsRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/envs", url.PathEscape(workspaceID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list envs")
	}

	return respData.Data, nil
}

// ListAppEnvs 获取应用可用环境，包含标准环境和该应用专属的特性环境。
func (c *SvcBasedClient) ListAppEnvs(ctx context.Context, appID string) ([]Env, error) {
	url := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/envs", appID)

	var respData ListEnvsRespData
	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app envs")
	}

	return respData.Data, nil
}

// GetEnv 获取环境详情
func (c *SvcBasedClient) GetEnv(ctx context.Context, envID string) (*Env, error) {
	var respData GetEnvRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/envs/%s", url.PathEscape(envID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get env")
	}

	return &respData.Data, nil
}

// GetEnvByName 按工作空间和环境名称查询环境，支持特性环境。
func (c *SvcBasedClient) GetEnvByName(ctx context.Context, workspaceID, envName string) (*Env, error) {
	var respData GetEnvRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/envs/%s",
		url.PathEscape(workspaceID), url.PathEscape(envName))
	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "get env by name")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get env by name")
	}
	return &respData.Data, nil
}

// CreateEnv 创建环境
func (c *SvcBasedClient) CreateEnv(ctx context.Context, workspaceID string, body CreateEnvBody) (string, error) {
	var respData CreateEnvRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/envs", url.PathEscape(workspaceID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return "", formatAPIError(resp, "create env")
	}

	return respData.Data.ID, nil
}

// UpdateEnvBasicInfo 更新环境基本信息
func (c *SvcBasedClient) UpdateEnvBasicInfo(ctx context.Context, envID string, body UpdateEnvBasicInfoBody) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/envs/%s/basic-info", url.PathEscape(envID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "update env basic info")
	}

	return nil
}

// DeleteEnv 删除环境
func (c *SvcBasedClient) DeleteEnv(ctx context.Context, envID string) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/envs/%s", url.PathEscape(envID))

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete env")
	}

	return nil
}

// ListWorkspaceApms 获取工作空间下的 APM 列表及环境绑定关系
func (c *SvcBasedClient) ListWorkspaceApms(ctx context.Context, workspaceID string) ([]WorkspaceApm, error) {
	var respData ListWorkspaceApmsRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/bkmonitor/apms", url.PathEscape(workspaceID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list workspace apms")
	}

	return respData.Data.Results, nil
}

// GetEnvApmTelemetry 查询环境绑定 APM 的数据上报开关状态
func (c *SvcBasedClient) GetEnvApmTelemetry(ctx context.Context, envID string) (*EnvApmTelemetry, error) {
	var respData GetEnvApmTelemetryRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/envs/%s/bkmonitor/apm/telemetry", url.PathEscape(envID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get env apm telemetry")
	}

	return &respData.Data, nil
}

// UpdateEnvApmTelemetry 变更环境绑定 APM 的数据上报开关状态
func (c *SvcBasedClient) UpdateEnvApmTelemetry(
	ctx context.Context, envID string, body UpdateEnvApmTelemetryBody,
) (*UpdateEnvApmTelemetryResult, error) {
	var respData UpdateEnvApmTelemetryRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/envs/%s/bkmonitor/apm/telemetry", url.PathEscape(envID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Put(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "update env apm telemetry")
	}

	return &respData.Data, nil
}

// CreateFeatureEnv 创建特性环境，返回服务端生成的环境名称和独立命名空间。
func (c *SvcBasedClient) CreateFeatureEnv(ctx context.Context, appID string, body CreateFeatureEnvBody) (*Env, error) {
	url := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/feat-envs", appID)

	var respData GetEnvRespData
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return nil, formatAPIError(resp, "create feature env")
	}

	return &respData.Data, nil
}

// ResolveApp 通过 ID 或 Name 解析应用，返回 appID
func (c *SvcBasedClient) ResolveApp(ctx context.Context, workspaceID, input string) (string, error) {
	var respData struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/workspaces/%s/apps/resolve/%s",
		url.PathEscape(workspaceID),
		url.PathEscape(input),
	)

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return "", errors.Wrap(err, "resolve app")
	}
	if resp.StatusCode() == http.StatusNotFound {
		return "", errors.Errorf("app %s not found in workspace %s", input, workspaceID)
	}
	if resp.StatusCode() != http.StatusOK {
		return "", formatAPIError(resp, "resolve app")
	}

	return respData.Data.ID, nil
}

// ListApps 获取应用列表
func (c *SvcBasedClient) ListApps(ctx context.Context, workspaceID string) ([]AppMinimal, error) {
	var respData ListAppsRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/apps", url.PathEscape(workspaceID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list apps")
	}

	return respData.Data, nil
}

// GetAppMinimal 获取应用，过滤 ListApps 结果。
// 假如：直接从 GetApp 接口获取，resp body 有太多字段，导致 cli 场景使用不便，也用不到这些字段。
func (c *SvcBasedClient) GetAppMinimal(ctx context.Context, workspaceID, appID string) (*AppMinimal, error) {
	apps, err := c.ListApps(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	for i, app := range apps {
		if app.ID == appID {
			return &apps[i], nil
		}
	}

	return nil, errors.Errorf("app %s not found", appID)
}

// GetApp 获取应用完整定义（含 BuildConfig / AppModelSpec）
func (c *SvcBasedClient) GetApp(ctx context.Context, appID string) (*AppFull, error) {
	var respData GetAppFullRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get app")
	}

	return &respData.Data, nil
}

// DeleteApp 删除应用
func (c *SvcBasedClient) DeleteApp(ctx context.Context, appID string) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete app")
	}

	return nil
}

// UpdateAppDisplayName 更新应用显示名
func (c *SvcBasedClient) UpdateAppDisplayName(ctx context.Context, appID, displayName string) error {
	body := UpdateAppDisplayNameBody{DisplayName: displayName}
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/display-name", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "update app display name")
	}

	return nil
}

// UpdateAppBuildConfig 更新应用构建配置
func (c *SvcBasedClient) UpdateAppBuildConfig(ctx context.Context, appID string, body AppBuildConfigUpdateBody) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/build-configs", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "update app build config")
	}

	return nil
}

// GetAppIDAutoSuffix 获取应用 ID 自动后缀（后端生成）
func (c *SvcBasedClient) GetAppIDAutoSuffix(ctx context.Context) (string, error) {
	var respData GetAppIDAutoSuffixRespData
	path := "/bkms/v1/bkms-server/apps/auto-id-suffix"

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != http.StatusOK {
		return "", formatAPIError(resp, "get app id auto suffix")
	}

	return respData.Suffix, nil
}

// CreateApp 创建应用
func (c *SvcBasedClient) CreateApp(ctx context.Context, workspaceID string, body any) (*AppMinimal, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/apps", url.PathEscape(workspaceID))

	var respData CreateAppRespData
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return nil, formatAPIError(resp, "create app")
	}

	return &respData.Data, nil
}

// CreateBKMSApp 创建平台托管应用
func (c *SvcBasedClient) CreateBKMSApp(ctx context.Context, workspaceID string, body any) (*AppMinimal, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/bkmsapps", url.PathEscape(workspaceID))

	var respData CreateAppRespData
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return nil, formatAPIError(resp, "create app")
	}

	return &respData.Data, nil
}

// CreateAppBuild 执行应用构建
func (c *SvcBasedClient) CreateAppBuild(ctx context.Context, appID string, opts BuildOptions) error {
	body := map[string]any{
		"imageTag": opts.ImageTag,
	}
	// --branch 保持旧请求体，只传 branch。prompt 里已有脚本继续用 --branch，
	// 服务端在 revision 为空时按这个字段检出。Tag / Commit 走新字段，不能再写进 branch
	if opts.RevisionType == "" || opts.RevisionType == "branch" {
		body["branch"] = opts.Revision
	} else {
		body["revisionType"] = opts.RevisionType
		body["revision"] = opts.Revision
	}
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/builds", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Post(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "create app build")
	}

	return nil
}

// ListAppImages 获取应用镜像列表（因 cli 场景，默认只提供前 10 条）
func (c *SvcBasedClient) ListAppImages(ctx context.Context, appID, keyword string) ([]Image, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/images", url.PathEscape(appID))
	queryParams := map[string]string{
		"keyword":  keyword,
		"page":     "1",
		"pageSize": "10",
	}

	var respData ListAppImagesResp
	resp, err := c.cli.R().SetContext(ctx).SetQueryParams(queryParams).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app images")
	}

	return respData.Data.Results, nil
}

// RefreshAppImages 手动刷新应用镜像快照（从镜像仓库同步最新 tag 列表）
func (c *SvcBasedClient) RefreshAppImages(ctx context.Context, appID string) (*RefreshAppImagesResult, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/images/refresh", url.PathEscape(appID))

	var respData RefreshAppImagesResp
	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "refresh app images")
	}

	return &respData.Data, nil
}

// PromoteAppImage 晋级应用镜像 tag（晋级后才允许部署到生产环境）
func (c *SvcBasedClient) PromoteAppImage(ctx context.Context, appID, tag string) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/images/%s/promote",
		url.PathEscape(appID),
		url.PathEscape(tag),
	)

	resp, err := c.cli.R().SetContext(ctx).Patch(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "promote app image %s", tag)
	}

	return nil
}

// ListAppConfigFiles 获取应用配置文件列表
func (c *SvcBasedClient) ListAppConfigFiles(ctx context.Context, appID, envName string) ([]AppConfigFile, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/app-config-files", url.PathEscape(appID))

	var respData ListAppConfigFilesRespData
	req := c.cli.R().SetContext(ctx).SetResult(&respData)
	if envName != "" {
		req.SetQueryParam("envName", envName)
	}

	resp, err := req.Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app config files")
	}

	return respData.Items, nil
}

// GetAppConfigFileDetails 获取应用配置文件详情
func (c *SvcBasedClient) GetAppConfigFileDetails(
	ctx context.Context,
	appID, fileID string,
) (*AppConfigFileDetails, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-files/%s/details",
		url.PathEscape(appID),
		url.PathEscape(fileID),
	)

	var details AppConfigFileDetails
	resp, err := c.cli.R().SetContext(ctx).SetResult(&details).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get app config file details")
	}

	return &details, nil
}

// CreateAppConfigFile 创建应用配置文件
func (c *SvcBasedClient) CreateAppConfigFile(
	ctx context.Context,
	appID string,
	opts CreateAppConfigFileOptions,
) (*AppConfigFile, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/app-config-files", url.PathEscape(appID))
	body := map[string]any{
		"name":                opts.Name,
		"type":                opts.Type,
		"baseAppConfigFileID": opts.BaseAppConfigFileID,
		"contentSourceType":   opts.ContentSourceType,
		"envName":             opts.EnvName,
		"fileFormat":          opts.FileFormat,
		"description":         opts.Description,
	}

	var respData struct {
		Item *AppConfigFile `json:"item"`
	}
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "create app config file")
	}
	if respData.Item == nil {
		return nil, errors.New("create app config file returned empty item")
	}

	return respData.Item, nil
}

// ListAppConfigFileVersions 获取应用配置文件历史版本列表
func (c *SvcBasedClient) ListAppConfigFileVersions(
	ctx context.Context,
	appID string,
	opts ListAppConfigFileVersionsOptions,
) (*PaginatedAppConfigFileVersions, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/app-config-file/versions", url.PathEscape(appID))

	page := opts.Page
	if page <= 0 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = DefaultListAppConfigFileVersionsPageSize
	}

	var respData ListAppConfigFileVersionsRespData
	req := c.cli.R().SetContext(ctx).SetResult(&respData).SetQueryParams(map[string]string{
		"page":     strconv.Itoa(page),
		"pageSize": strconv.Itoa(pageSize),
	})
	if opts.AppConfigFileID != "" {
		req.SetQueryParam("appConfigFileID", opts.AppConfigFileID)
	}
	if opts.EnvName != "" {
		req.SetQueryParam("envName", opts.EnvName)
	}
	if opts.Name != "" {
		req.SetQueryParam("name", opts.Name)
	}
	if opts.Version != nil {
		req.SetQueryParam("version", strconv.FormatInt(*opts.Version, 10))
	}
	if opts.Creator != "" {
		req.SetQueryParam("creator", opts.Creator)
	}
	if opts.Description != "" {
		req.SetQueryParam("description", opts.Description)
	}

	resp, err := req.Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app config file versions")
	}

	return &respData.Data, nil
}

// GetAppConfigFileVersion 获取应用配置文件某个历史版本详情
func (c *SvcBasedClient) GetAppConfigFileVersion(
	ctx context.Context,
	appID, versionID string,
) (*AppConfigFileVersion, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-file/versions/%s",
		url.PathEscape(appID),
		url.PathEscape(versionID),
	)

	var respData GetAppConfigFileVersionRespData
	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get app config file version")
	}

	return &respData.Data, nil
}

// DeleteAppConfigFileVersion 删除应用配置文件某个历史版本
func (c *SvcBasedClient) DeleteAppConfigFileVersion(
	ctx context.Context,
	appID, versionID string,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-file/versions/%s",
		url.PathEscape(appID),
		url.PathEscape(versionID),
	)

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "delete app config file version")
	}

	return nil
}

// RollbackAppConfigFileVersion 回滚到应用配置文件某个历史版本
func (c *SvcBasedClient) RollbackAppConfigFileVersion(
	ctx context.Context,
	appID, versionID string,
	opts RollbackAppConfigFileVersionOptions,
) (*AppConfigFile, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-file/versions/%s/rollback",
		url.PathEscape(appID),
		url.PathEscape(versionID),
	)
	body := map[string]any{
		"currentVersion": opts.CurrentVersion,
		"description":    opts.Description,
	}

	var respData RollbackAppConfigFileVersionRespData
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "rollback app config file version")
	}

	return &respData.Data, nil
}

// UpdateAppConfigFileContent 更新应用配置文件 Content
func (c *SvcBasedClient) UpdateAppConfigFileContent(
	ctx context.Context,
	appID, fileID string,
	opts AppConfigFileContentOptions,
) (*AppConfigFileContentUpdateResult, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-files/%s/content",
		url.PathEscape(appID),
		url.PathEscape(fileID),
	)
	body := map[string]any{
		"content":        opts.Content,
		"description":    opts.Description,
		"currentVersion": opts.CurrentVersion,
	}

	var result AppConfigFileContentUpdateResult
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&result).Put(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "update app config file content")
	}

	return &result, nil
}

// UpdateAppConfigFileOverlayContent 更新应用配置文件 OverlayContent
func (c *SvcBasedClient) UpdateAppConfigFileOverlayContent(
	ctx context.Context,
	appID, fileID string,
	opts AppConfigFileContentOptions,
) (*AppConfigFileContentUpdateResult, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-config-files/%s/overlay-content",
		url.PathEscape(appID),
		url.PathEscape(fileID),
	)
	body := map[string]any{
		"overlayContent": opts.Content,
		"description":    opts.Description,
		"currentVersion": opts.CurrentVersion,
	}

	var result AppConfigFileContentUpdateResult
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&result).Put(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "update app config file overlay content")
	}

	return &result, nil
}

// ListBuildRecords 获取应用构建记录（因 cli 场景，默认只提供前 10 条）
func (c *SvcBasedClient) ListBuildRecords(ctx context.Context, appID, keyword string) ([]BuildRecord, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/builds", url.PathEscape(appID))
	queryParams := map[string]string{
		"keyword":  keyword,
		"page":     "1",
		"pageSize": "10",
	}

	var respData ListBuildRecordsRespData
	resp, err := c.cli.R().SetContext(ctx).SetQueryParams(queryParams).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list build records")
	}

	return respData.Data.Results, nil
}

// CreateAppHelmDeploy 执行 Helm 应用部署
func (c *SvcBasedClient) CreateAppHelmDeploy(
	ctx context.Context,
	appID, envName string,
	opts HelmDeployOptions,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/helm-deploys",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		"imageTag":        opts.ImageTag,
		"chartVersion":    opts.ChartVersion,
		"valuesFileID":    opts.ValuesFileID,
		"trafficLaneName": opts.TrafficLaneName,
	}

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Post(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "create app helm deploy")
	}

	return nil
}

// ListHelmDeployRecords 获取应用 Helm 部署记录（因 cli 场景，默认只提供前 10 条）
func (c *SvcBasedClient) ListHelmDeployRecords(
	ctx context.Context, appID, envName, trafficLaneName, keyword string,
) ([]HelmDeployRecord, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/helm-deploys",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	queryParams := map[string]string{
		"trafficLaneName": trafficLaneName,
		"keyword":         keyword,
		"page":            "1",
		"pageSize":        "10",
	}

	var respData ListHelmDeployRecordsRespData
	resp, err := c.cli.R().SetContext(ctx).SetQueryParams(queryParams).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list helm deploy records")
	}

	return respData.Data.Results, nil
}

// ListBKMSAppDeployRecords 获取 bkmsApp 应用部署记录列表（因 cli 场景，默认只提供前 10 条）
// 旧 trpc / taf 应用同样走这个接口。
func (c *SvcBasedClient) ListBKMSAppDeployRecords(
	ctx context.Context, appID, envName, keyword, trafficLaneName string,
) ([]BKMSAppDeployRecord, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/bkmsapp-deploys",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	queryParams := map[string]string{
		"keyword":         keyword,
		"trafficLaneName": trafficLaneName,
		"page":            "1",
		"pageSize":        "10",
	}

	var respData BKMSAppDeployRecordsResp
	resp, err := c.cli.R().SetContext(ctx).SetQueryParams(queryParams).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list bkmsapp deploy records")
	}

	return respData.Data.Results, nil
}

// CreateBKMSAppDeploy 部署 bkmsApp 应用
func (c *SvcBasedClient) CreateBKMSAppDeploy(
	ctx context.Context, appID, envName string, opts BKMSAppDeployOptions,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/bkmsapp-deploys",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		"imageTag":        opts.ImageTag,
		"replicas":        opts.Replicas,
		"trafficLaneName": opts.TrafficLaneName,
	}
	if opts.RolloutStrategyID != "" {
		body["releaseStrategyID"] = opts.RolloutStrategyID
	}
	// 仅配置更新才声明检查；缺省时旧客户端仍按镜像 Tag 直接发布
	if opts.ConfigOnly {
		body["configOnly"] = true
	}

	// 部署是非幂等写操作，不使用自动重试，避免请求被重复提交
	resp, err := c.noRetryCli.R().SetContext(ctx).SetBody(body).Post(path)
	if err != nil {
		return errors.Wrap(err, "create bkmsapp deploy request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "create bkmsapp deploy")
	}

	return nil
}

// DeleteBKMSAppDeploy 删除 bkmsApp 应用部署
func (c *SvcBasedClient) DeleteBKMSAppDeploy(ctx context.Context, appID, envName string) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/bkmsapp-deploys",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete bkmsapp deploy")
	}

	return nil
}

// PreCheckBKMSAppDeploy bkmsApp 应用部署前检查
func (c *SvcBasedClient) PreCheckBKMSAppDeploy(
	ctx context.Context,
	appID, envName string,
) (*DeployPrecheckResult, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/bkmsapp-deploys/precheck",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	return c.preCheckDeploy(ctx, path, "precheck bkmsapp deploy")
}

// DeleteHelmDeploy 删除 Helm 部署
func (c *SvcBasedClient) DeleteHelmDeploy(ctx context.Context, appID, envName, deployID string) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/helm-deploys/%s",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(deployID),
	)

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete helm deploy")
	}

	return nil
}

// GrayscaleUpdateInstance 灰度更新 Trpc 实例
func (c *SvcBasedClient) GrayscaleUpdateInstance(
	ctx context.Context, appID, envName, imageTag string, instanceIDs []string, updateStrategy string,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		// fixme 泳道支持
		"imageTag":       imageTag,
		"instanceIDs":    instanceIDs,
		"updateStrategy": updateStrategy,
	}

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "update trpc instance")
	}

	return nil
}

// BatchUpdateInstance 全量更新 Trpc 实例
func (c *SvcBasedClient) BatchUpdateInstance(
	ctx context.Context, appID, envName, imageTag, updateStrategy string,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)
	body := map[string]any{
		"imageTag":       imageTag,
		"updateStrategy": updateStrategy,
	}

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "update trpc instance")
	}

	return nil
}

// ListAppInstances 获取应用实例列表
func (c *SvcBasedClient) ListAppInstances(
	ctx context.Context,
	appID, envName string,
	opts ListAppInstancesOptions,
) (*PaginatedInstances, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	page := opts.Page
	if page <= 0 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = DefaultListAppInstancesPageSize
	}

	// podIP / nodeIP 以重复参数传递，后端按多值 OR 过滤
	query := url.Values{
		"page":     {strconv.Itoa(page)},
		"pageSize": {strconv.Itoa(pageSize)},
		"podIP":    opts.PodIPs,
		"nodeIP":   opts.NodeIPs,
	}

	var respData ListAppInstancesRespData
	resp, err := c.cli.R().SetContext(ctx).SetQueryParamsFromValues(query).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app instances")
	}

	return &respData.Data, nil
}

// ListAppInstanceLogs 获取应用实例（Pod）日志
func (c *SvcBasedClient) ListAppInstanceLogs(
	ctx context.Context,
	appID, envName, instanceID string,
	opts ListAppInstanceLogsOptions,
) ([]LogEntry, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/%s/logs",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(instanceID),
	)

	query := url.Values{
		"previous":  {strconv.FormatBool(opts.Previous)},
		"tailLines": {strconv.FormatInt(opts.TailLines, 10)},
	}

	var respData ListAppInstanceLogsRespData
	resp, err := c.cli.R().SetContext(ctx).SetQueryParamsFromValues(query).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "list app instance logs request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app instance logs")
	}

	return respData.Data, nil
}

// DownloadAppInstanceLogs 下载应用实例（Pod）日志，读取完整内容后返回日志数据与附件文件名。
func (c *SvcBasedClient) DownloadAppInstanceLogs(
	ctx context.Context,
	appID, envName, instanceID string,
	opts DownloadAppInstanceLogsOptions,
) (*DownloadAppInstanceLogsOutput, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/%s/logs/download",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(instanceID),
	)

	query := url.Values{
		"previous": {strconv.FormatBool(opts.Previous)},
	}

	resp, err := c.downloadCli.R().
		SetContext(ctx).
		SetQueryParamsFromValues(query).
		SetDoNotParseResponse(true).
		Get(path)
	if err != nil {
		return nil, errors.Wrap(err, "download app instance logs request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "download app instance logs")
	}

	rawBody := resp.RawBody()
	defer rawBody.Close()

	content, err := io.ReadAll(rawBody)
	if err != nil {
		return nil, errors.Wrap(err, "read app instance logs response")
	}

	return &DownloadAppInstanceLogsOutput{
		Content: content,
		Filename: attachmentFilename(
			resp.Header().Get("Content-Disposition"),
			fmt.Sprintf("%s.log", instanceID),
		),
	}, nil
}

// attachmentFilename 从 Content-Disposition 响应头解析附件文件名，解析失败时返回 fallback。
func attachmentFilename(disposition, fallback string) string {
	if disposition == "" {
		return fallback
	}
	_, params, err := mime.ParseMediaType(disposition)
	if err != nil {
		return fallback
	}
	if name := params["filename"]; name != "" {
		return name
	}
	return fallback
}

// isTimeoutError 判断错误是否为请求超时（含 http client 超时与 context deadline）。
func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// ListEvents 获取应用环境事件列表。
func (c *SvcBasedClient) ListEvents(
	ctx context.Context,
	appID, envName string,
	opts ListEventsOptions,
) (*ListEventsOutput, error) {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/events",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	page := opts.Page
	if page <= 0 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = DefaultListAppInstancesPageSize
	}

	// instanceID 以重复参数传递，后端按列表过滤
	query := url.Values{
		"page":     {strconv.Itoa(page)},
		"pageSize": {strconv.Itoa(pageSize)},
	}
	if opts.Level != "" {
		query.Set("level", opts.Level)
	}
	for _, id := range opts.InstanceIDs {
		query.Add("instanceID", id)
	}

	var respData struct {
		Data struct {
			Count   string  `json:"count"`
			Results []Event `json:"results"`
		} `json:"data"`
	}
	resp, err := c.eventsCli.R().
		SetContext(ctx).
		SetQueryParamsFromValues(query).
		SetResult(&respData).
		Get(path)
	if err != nil {
		// 用户取消（如 Ctrl+C）保持原错误，由上层按取消处理
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if isTimeoutError(err) {
			return nil, errors.Errorf(
				"list events timed out after %d seconds, the environment may have many pods, please retry later",
				int(eventsRequestTimeout.Seconds()),
			)
		}
		return nil, errors.Wrap(err, "list events request failed")
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list events")
	}

	return &ListEventsOutput{
		Events: respData.Data.Results,
		Total:  parseRecordCount(respData.Data.Count),
	}, nil
}

// UpdateInstancePolaris 更新实例北极星权重/隔离状态
func (c *SvcBasedClient) UpdateInstancePolaris(
	ctx context.Context, appID, envName string, opts UpdateInstancePolarisOptions,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/operations/polaris",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(opts).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "update instance polaris")
	}

	return nil
}

// BatchDeleteInstances 批量删除实例
func (c *SvcBasedClient) BatchDeleteInstances(
	ctx context.Context, appID, envName string, opts BatchDeleteInstancesOptions,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/operations/batch_delete",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(opts).Post(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "batch delete instances")
	}

	return nil
}

// ListTrpcAdminCmds 查询 Trpc 管理命令列表
func (c *SvcBasedClient) ListTrpcAdminCmds(
	ctx context.Context, appID, envName string, instanceIDs []string,
) ([]string, error) {
	var respData ListTrpcAdminCmdsRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/admin-cmds",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	req := c.cli.R().SetContext(ctx).SetResult(&respData)
	for _, id := range instanceIDs {
		req.QueryParam.Add("instanceIDs", id)
	}
	resp, err := req.Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list trpc admin cmds")
	}

	return respData.Data.Results, nil
}

// ExecuteTrpcAdminCmd 执行 Trpc 管理命令
func (c *SvcBasedClient) ExecuteTrpcAdminCmd(
	ctx context.Context, appID, envName string, opts ExecuteTrpcAdminCmdOptions,
) ([]AdminCmdResult, error) {
	var respData ExecuteAdminCmdRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/admin-cmds",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(opts).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "execute trpc admin cmd")
	}

	return respData.Data.Results, nil
}

// ExecuteTafAdminCmd 执行 Taf 管理命令
func (c *SvcBasedClient) ExecuteTafAdminCmd(
	ctx context.Context, appID, envName string, opts ExecuteTafAdminCmdOptions,
) ([]AdminCmdResult, error) {
	var respData ExecuteAdminCmdRespData
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/instances/taf-admin-cmds",
		url.PathEscape(appID),
		url.PathEscape(envName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(opts).SetResult(&respData).Post(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "execute taf admin cmd")
	}

	return respData.Data.Results, nil
}

func (c *SvcBasedClient) preCheckDeploy(ctx context.Context, path, op string) (*DeployPrecheckResult, error) {
	var respData DeployPrecheckResult
	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "%s", op)
	}
	respData.Normalize()
	return &respData, nil
}

// --- AppSpec method implementations ---

// GetAppDetail queries the full app detail to retrieve type and start command info.
func (c *SvcBasedClient) GetAppDetail(ctx context.Context, appID string) (*AppDetail, error) {
	var respData GetAppDetailRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, errors.Wrapf(err, "get app detail %s", appID)
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "get app detail %s", appID)
	}
	if respData.Data == nil {
		return nil, errors.Errorf("app %s not found", appID)
	}

	return respData.Data, nil
}

// GetAppSpecDefaultSection 获取应用默认 section 配置。
func (c *SvcBasedClient) GetAppSpecDefaultSection(
	ctx context.Context,
	appID string,
	section AppSpecSectionName,
	result any,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-spec/default-%s",
		url.PathEscape(appID),
		url.PathEscape(string(section)),
	)
	return c.getAppSpecSection(ctx, path, fmt.Sprintf("get default %s", section), result)
}

// GetAppSpecEnvEffectiveSection 获取应用环境生效 section 配置。
func (c *SvcBasedClient) GetAppSpecEnvEffectiveSection(
	ctx context.Context,
	appID, envName string,
	section AppSpecSectionName,
	result any,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/app-spec/%s/effective",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(string(section)),
	)
	return c.getAppSpecSection(ctx, path, fmt.Sprintf("get env effective %s", section), result)
}

func (c *SvcBasedClient) getAppSpecSection(ctx context.Context, path, desc string, result any) error {
	type respWrapper struct {
		Data any `json:"data"`
	}
	wrapper := &respWrapper{Data: result}
	resp, err := c.cli.R().SetContext(ctx).SetResult(wrapper).Get(path)
	if err != nil {
		return errors.Wrap(err, desc)
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "%s", desc)
	}
	return nil
}

// SetAppSpecDefaultSection sets the default section config for an application.
func (c *SvcBasedClient) SetAppSpecDefaultSection(
	ctx context.Context,
	appID string,
	section AppSpecSectionName,
	body any,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/app-spec/default-%s",
		url.PathEscape(appID),
		url.PathEscape(string(section)),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return errors.Wrapf(err, "set default %s config", section)
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "set default %s config", section)
	}

	return nil
}

// SetAppSpecEnvSection sets the environment-specific section override.
func (c *SvcBasedClient) SetAppSpecEnvSection(
	ctx context.Context,
	appID, envName string,
	section AppSpecSectionName,
	body any,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/app-spec/%s",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(string(section)),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return errors.Wrapf(err, "set %s config for env %s", section, envName)
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "set %s config for env %s", section, envName)
	}

	return nil
}

// DeleteAppSpecEnvSection deletes the environment-specific section override (resets to default).
func (c *SvcBasedClient) DeleteAppSpecEnvSection(
	ctx context.Context,
	appID, envName string,
	section AppSpecSectionName,
) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/envs/%s/app-spec/%s",
		url.PathEscape(appID),
		url.PathEscape(envName),
		url.PathEscape(string(section)),
	)

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return errors.Wrapf(err, "delete %s config for env %s", section, envName)
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "delete %s config for env %s", section, envName)
	}

	return nil
}

// UpdateAppStartCommand updates the app start command via the appropriate API based on app type.
// bkmsApp 应用使用 startup-config（请求体平铺），旧 trpc / taf 应用继续使用各自的 spec 接口。
func (c *SvcBasedClient) UpdateAppStartCommand(ctx context.Context, appID, appType string, body any) error {
	var specPath string
	switch appType {
	case constant.AppTypeBKMSApp:
		specPath = "startup-config"
	case constant.AppTypeTrpc:
		specPath = "trpc-spec"
	case constant.AppTypeTaf:
		specPath = "taf-spec"
	default:
		return errors.Errorf("app type %q does not support start command configuration", appType)
	}

	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/%s", url.PathEscape(appID), url.PathEscape(specPath))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return errors.Wrapf(err, "update start command for app %s", appID)
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "update start command for app %s", appID)
	}

	return nil
}

// ListAppPolarisConfigs 获取应用的北极星配置列表
func (c *SvcBasedClient) ListAppPolarisConfigs(ctx context.Context, appID string) ([]PolarisConfig, error) {
	var respData ListPolarisConfigsRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/deps/polaris-configs", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list app polaris configs")
	}

	return respData.Data, nil
}

// CreateAppPolarisConfig 创建应用的北极星配置，返回配置名称
func (c *SvcBasedClient) CreateAppPolarisConfig(ctx context.Context, appID string, body any) (string, error) {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/deps/polaris-configs", url.PathEscape(appID))

	var respData CreatePolarisConfigRespData
	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return "", formatAPIError(resp, "create app polaris config")
	}

	return respData.Data.Name, nil
}

// DeleteAppPolarisConfig 删除应用的北极星配置
func (c *SvcBasedClient) DeleteAppPolarisConfig(ctx context.Context, appID, configName string) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/deps/polaris-configs/%s",
		url.PathEscape(appID),
		url.PathEscape(configName),
	)

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete app polaris config")
	}

	return nil
}

// ListWorkspaceComponents 获取工作空间组件列表
func (c *SvcBasedClient) ListWorkspaceComponents(
	ctx context.Context,
	workspaceID string,
) ([]WorkspaceComponent, error) {
	var respData ListWorkspaceComponentsRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/workspaces/%s/components", url.PathEscape(workspaceID))

	resp, err := c.cli.R().SetContext(ctx).SetResult(&respData).Get(path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, formatAPIError(resp, "list workspace components")
	}

	return respData.Data, nil
}

// CreateAppComponent 添加应用组件，返回组件名称
func (c *SvcBasedClient) CreateAppComponent(ctx context.Context, appID string, body any) (string, error) {
	var respData CreateAppComponentRespData
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/components", url.PathEscape(appID))

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).SetResult(&respData).Post(path)
	if err != nil {
		return "", err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusCreated {
		return "", formatAPIError(resp, "create app component")
	}

	return respData.Data.Name, nil
}

// DeleteAppComponent 删除应用组件
func (c *SvcBasedClient) DeleteAppComponent(ctx context.Context, appID, compName string) error {
	path := fmt.Sprintf("/bkms/v1/bkms-server/apps/%s/components/%s", url.PathEscape(appID), url.PathEscape(compName))

	resp, err := c.cli.R().SetContext(ctx).Delete(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "delete app component")
	}

	return nil
}

// PatchAppPolarisConfig 更新应用的北极星配置（部分更新）
func (c *SvcBasedClient) PatchAppPolarisConfig(ctx context.Context, appID, configName string, body any) error {
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/deps/polaris-configs/%s",
		url.PathEscape(appID),
		url.PathEscape(configName),
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Patch(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK {
		return formatAPIError(resp, "patch app polaris config")
	}

	return nil
}

// UpdatePolarisConfigEnvWeight 更新北极星配置在指定环境下的全局默认权重（对该环境所有实例生效）
func (c *SvcBasedClient) UpdatePolarisConfigEnvWeight(
	ctx context.Context,
	appID, configName, envName string,
	weight int32,
) error {
	body := UpdatePolarisConfigEnvWeightBody{Weight: weight}
	path := fmt.Sprintf(
		"/bkms/v1/bkms-server/apps/%s/deps/polaris-configs/%s/envs/%s/weight",
		appID, configName, envName,
	)

	resp, err := c.cli.R().SetContext(ctx).SetBody(body).Put(path)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusOK && resp.StatusCode() != http.StatusNoContent {
		return formatAPIError(resp, "update polaris config env weight")
	}

	return nil
}

// truncateBody 将响应体截断到 500 字符，超出部分用 "..." 替代，便于错误信息展示
func truncateBody(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) <= 500 {
		return s
	}
	return s[:500] + "..."
}

// formatAPIError 将非 2xx 的 API 响应包装为错误，并附带服务端返回的 trace id，
// 方便按 trace id 在 APM / 日志系统中定位问题。
// format 与 args 按 fmt.Sprintf 规则构造动作描述，避免调用方手动拼接。
func formatAPIError(resp *resty.Response, format string, args ...any) error {
	action := fmt.Sprintf(format, args...)
	return errors.Errorf("%s failed: [%d] -> %s%s",
		action, resp.StatusCode(), truncateBody(resp.Body()), traceIDSuffix(resp.Header()))
}

// traceIDSuffix 返回附加在错误信息末尾的 trace id 说明，响应未携带 trace id 时返回空字符串。
func traceIDSuffix(header http.Header) string {
	if traceID := header.Get(headerTraceID); traceID != "" {
		return fmt.Sprintf(" (trace_id: %s)", traceID)
	}
	return ""
}

// logResponse 在 debug 级别输出每个请求的状态码与 trace id，便于按 trace id 定位服务端日志。
// 只输出 URL path，避免 query 中的 access_token 等敏感参数进入日志。
func logResponse(_ *resty.Client, resp *resty.Response) error {
	path := ""
	if raw := resp.Request.RawRequest; raw != nil {
		path = raw.URL.Path
	}
	slog.DebugContext(resp.Request.Context(), "bkms api request",
		"method", resp.Request.Method,
		"path", path,
		"status", resp.StatusCode(),
		"trace_id", resp.Header().Get(headerTraceID),
		"duration", resp.Time(),
	)
	return nil
}
