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

package bcs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/TencentBlueKing/bk-apigateway-sdks/core/bkapi"
	"github.com/TencentBlueKing/bk-apigateway-sdks/core/define"
	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/httpresp"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/apm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

// projectNotFoundBusinessCodes BCS 项目不存在时返回的业务码：
// 40404 为 bcs-project-manager 直接返回，1405516 为经 bcs-api-gateway 转发后返回（message: project is not exists）
var projectNotFoundBusinessCodes = []int{40404, 1405516}

// Client BCS API 客户端接口
type Client interface {
	// ListAuthorizedProjects 获取有权限的项目列表
	ListAuthorizedProjects(ctx context.Context) ([]Project, error)
	// GetProject 根据项目 id, 获取项目详情
	GetProject(ctx context.Context, id string) (*Project, error)
	// CreateProject 创建 BCS 项目
	CreateProject(ctx context.Context, in CreateProjectInput) (*Project, error)
	// ListClustersByProject 获取项目下的集群列表
	ListClustersByProject(ctx context.Context, projectID string) ([]Cluster, error)
	// ListNamespacesByCluster 获取集群下的命名空间列表
	ListNamespacesByCluster(ctx context.Context, projectID, clusterID string) ([]Namespace, error)
	// CreateWebConsole 创建 web console 会话，返回 web console 访问链接
	CreateWebConsole(
		ctx context.Context,
		projectID, clusterID, namespace, podName, containerName, command string,
	) (string, error)
	// ListUserTokens 获取用户的 BCS Token 列表
	ListUserTokens(ctx context.Context) ([]UserToken, error)
	// GetClusterOverview 从 bk-bcs 获取集群概览。
	GetClusterOverview(ctx context.Context, projectCode, clusterID string) (*ClusterOverview, error)
	// MonitorQuery 执行 bcs-monitor PromQL Instant Query（POST /v4/monitor/query/api/v1/query）
	MonitorQuery(ctx context.Context, projectCode, promql string) ([]MonitorSample, error)
}

// ApiClient api client
type ApiClient struct {
	define.BkApiClient
	user     auth.User
	userMode bool
}

// ClientOption 用于配置 BCS API 客户端的可选参数
type ClientOption struct {
	// UserMode 是否使用用户态认证
	UserMode bool
}

// New 创建 BCS API 客户端实例
//
// 默认使用应用认证模式：通过 bk_app_code 和 bk_app_secret 进行应用身份验证，
// BCS 后端通过解析 X-Bcs-Username 头获取用户信息。
//
// 当 opts.UserMode 为 true 时，使用用户态认证模式：在 x-bkapi-authorization 中
// 同时包含应用凭据和用户凭据（access_token 或 bk_ticket），适用于需要验证用户身份的接口。
func New(user auth.User, opts ...ClientOption) (Client, error) {
	if config.G.Development.UseStubBCS {
		log.InfoNoContext("use stub bcs client according to config")
		return NewStub(user), nil
	}

	var opt ClientOption
	if len(opts) > 0 {
		opt = opts[0]
	}

	client, err := newGateway("bcs-api-gateway", user, opt.UserMode)
	if err != nil {
		return nil, errors.Wrap(err, "init bcs-api-gateway")
	}
	return &ApiClient{BkApiClient: client, user: user, userMode: opt.UserMode}, nil
}

func newGateway(name string, user auth.User, userMode bool) (define.BkApiClient, error) {
	return bkapi.NewBkApiClient(name, bkapi.ClientConfig{
		BkApiUrlTmpl:  config.G.BkPlatUrls.BkApiUrlTmpl,
		Stage:         config.G.BkApiStages.BCS,
		ClientOptions: buildClientOptions(user, userMode, buildAuthorization(user, userMode)),
	})
}

// buildAuthorization 构造 x-bkapi-authorization 头的 JSON 值
func buildAuthorization(user auth.User, userMode bool) string {
	authMap := map[string]string{
		"bk_app_code":   config.G.BkApp.Code,
		"bk_app_secret": config.G.BkApp.Secret,
	}
	if userMode {
		authMap[user.Cred.CredKey()] = user.Cred.CredValue()
	}
	data, _ := json.Marshal(authMap)
	return string(data)
}

// buildClientOptions 构造 BkApiClient 选项列表
func buildClientOptions(user auth.User, userMode bool, authorization string) []define.BkApiClientOption {
	options := []define.BkApiClientOption{
		bkapi.OptSetRequestHeader("x-bkapi-authorization", authorization),
		tenant.OptBkApiTenantHeader(),
		bkapi.OptJsonResultProvider(),
		bkapi.OptTimeout(60 * time.Second),
	}
	if !userMode {
		options = append(options,
			bkapi.OptSetRequestHeader("X-Bcs-Username", user.ID),
			bkapi.OptJsonBodyProvider(),
		)
	}
	return options
}

// ListAuthorizedProjects 获取有权限的项目列表
func (c *ApiClient) ListAuthorizedProjects(ctx context.Context) ([]Project, error) {
	op := c.NewOperation(
		bkapi.OperationConfig{Name: "list_auth_projects", Method: "GET", Path: "/bcsproject/v1/authorized_projects"},
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return nil, err
	}

	projects := make([]Project, 0)
	for _, item := range mapx.GetList(result, "data.results") {
		if v, ok := item.(map[string]any); ok {
			projects = append(
				projects,
				Project{
					ID:          mapx.GetStr(v, "projectID"),
					Code:        mapx.GetStr(v, "projectCode"),
					Name:        mapx.GetStr(v, "name"),
					Kind:        mapx.GetStr(v, "kind"),
					Description: mapx.GetStr(v, "description"),
					BizID:       mapx.GetStr(v, "businessID"),
					IsOffline:   mapx.GetBool(v, "isOffline"),
				},
			)
		}
	}
	return projects, nil
}

// GetProject 根据项目 id, 获取项目详情
func (c *ApiClient) GetProject(ctx context.Context, id string) (*Project, error) {
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "get_project",
			Method: "GET",
			Path:   fmt.Sprintf("/bcsproject/v1/projects/%s", id),
		},
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		if isProjectNotFoundError(err) {
			return nil, errors.Wrapf(ErrProjectNotFound, "get project %s", id)
		}
		return nil, errors.Wrapf(err, "get project %s", id)
	}

	project, err := parseProject(mapx.GetMap(result, "data"))
	if err != nil {
		return nil, errors.Wrapf(err, "parse project %s", id)
	}
	return project, nil
}

// isProjectNotFoundError 只认 BCS 的业务码：项目不存在时 BCS 返回 HTTP 200 + projectNotFoundBusinessCodes。
// HTTP 404 来自网关或路由（如地址配置错误），不能当作项目不存在，否则会误走自动创建
func isProjectNotFoundError(err error) bool {
	var apiErr *apiError
	return errors.As(err, &apiErr) && lo.Contains(projectNotFoundBusinessCodes, apiErr.Code)
}

// CreateProject 创建 BCS 项目
func (c *ApiClient) CreateProject(ctx context.Context, in CreateProjectInput) (*Project, error) {
	body := map[string]any{
		"name":        in.Name,
		"projectCode": in.ProjectCode,
		"kind":        in.Kind,
	}
	if in.ProjectID != "" {
		body["projectID"] = in.ProjectID
	}
	if in.BusinessID != "" {
		body["businessID"] = in.BusinessID
	}

	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "create_project",
			Method: "POST",
			Path:   "/bcsproject/v1/projects",
		},
		bkapi.OptSetRequestBody(body),
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return nil, errors.Wrap(err, "create bcs project")
	}
	project, err := parseProject(mapx.GetMap(result, "data"))
	if err != nil {
		return nil, errors.Wrap(err, "parse created bcs project")
	}
	return project, nil
}

// ListClustersByProject 获取项目下的集群列表
func (c *ApiClient) ListClustersByProject(ctx context.Context, projectID string) ([]Cluster, error) {
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "list_project_clusters",
			Method: "GET",
			Path:   fmt.Sprintf("/v4/clustermanager/v1/projects/%s/clusters", projectID),
		},
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return nil, err
	}

	clusters := make([]Cluster, 0)
	for _, item := range mapx.GetList(result, "data") {
		if v, ok := item.(map[string]any); ok {
			if mapx.GetStr(v, "engineType") != "k8s" {
				continue
			}

			clusters = append(
				clusters,
				Cluster{
					ID:          mapx.GetStr(v, "clusterID"),
					Name:        mapx.GetStr(v, "clusterName"),
					Type:        mapx.GetStr(v, "clusterType"),
					Environment: mapx.GetStr(v, "environment"),
					// NOTE: is_shared 并非格式错误, 而是接口本身返回不规范
					IsShared:    mapx.GetBool(v, "is_shared"),
					Description: mapx.GetStr(v, "description"),
					Status:      mapx.GetStr(v, "status"),
					NetworkSettings: ClusterNetworkSettings{
						MaxServiceNum:   cast.ToUint32(mapx.Get(v, "networkSettings.maxServiceNum", 0)),
						ServiceIPv4CIDR: mapx.GetStr(v, "networkSettings.serviceIPv4CIDR"),
					},
				},
			)
		}
	}
	return clusters, nil
}

// ListNamespacesByCluster 获取集群下的命名空间列表
func (c *ApiClient) ListNamespacesByCluster(ctx context.Context, projectID, clusterID string) ([]Namespace, error) {
	// NOTE: 目前, BCS 的联邦集群采用另外一套接口. 暂时只考虑非联邦集群的场景
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "list_native_namespaces",
			Method: "GET",
			Path: fmt.Sprintf(
				"/bcsproject/v1/projects/%s/clusters/%s/native/namespaces",
				projectID, clusterID,
			),
		},
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return nil, err
	}

	namespaces := make([]Namespace, 0)
	for _, item := range mapx.GetList(result, "data") {
		if v, ok := item.(map[string]any); ok {
			namespaces = append(
				namespaces,
				Namespace{
					Name:   mapx.GetStr(v, "name"),
					Status: mapx.GetStr(v, "status"),
				},
			)
		}
	}
	return namespaces, nil
}

// CreateWebConsole 创建 web console 会话，返回 web console 访问链接
func (c *ApiClient) CreateWebConsole(
	ctx context.Context, projectID, clusterID, namespace, podName, containerName, command string,
) (string, error) {
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "create_web_console_session",
			Method: "POST",
			Path:   "/v4/webconsole/api/portal/projects/{projectCode}/clusters/{clusterID}/web_console/sessions/",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectCode": projectID,
			"clusterID":   clusterID,
		}),
		bkapi.OptSetRequestBody(map[string]any{
			"namespace":      namespace,
			"pod_name":       podName,
			"container_name": containerName,
			"operator":       auth.MustGetUser(ctx).ID,
			"command":        command,
		}),
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return "", err
	}

	return mapx.GetStr(result, "data.web_console_url"), nil
}

// handleOperation 发起请求并检查结果，返回响应数据 & 错误
func (c *ApiClient) handleOperation(
	ctx context.Context, apiOperation define.Operation,
) (result map[string]any, err error) {
	started := time.Now()
	defer metrics.ClientRequest("bcs", apiOperation.FullName(), started, &err)

	ctx, span := apm.StartClientSpan(ctx, "bcs", apiOperation.FullName())
	resp, err := apiOperation.SetContext(ctx).SetResult(&result).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if !httpresp.IsSuccess(resp) {
		errMsg, _ := io.ReadAll(resp.Body)
		if len(errMsg) == 0 {
			errMsg, _ = json.Marshal(result)
		}
		return nil, errors.Errorf("call bcs api %s failed, http code: %d, err: %s",
			apiOperation.FullName(), resp.StatusCode, errMsg)
	}

	if cast.ToInt(result["code"]) != 0 {
		return nil, &apiError{Code: cast.ToInt(result["code"]), Message: mapx.GetStr(result, "message")}
	}
	return result, nil
}

// ListUserTokens 获取 BCS Auth Info
func (c *ApiClient) ListUserTokens(ctx context.Context) ([]UserToken, error) {
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "list_user_tokens",
			Method: "GET",
			Path:   fmt.Sprintf("/v4/usermanager/v1/users/%s/tokens", c.user.ID),
		},
	)

	result, err := c.handleOperation(ctx, op)
	if err != nil {
		return nil, err
	}

	tokens := make([]UserToken, 0)
	for _, item := range mapx.GetList(result, "data") {
		if v, ok := item.(map[string]any); ok {
			token := UserToken{
				Token:  mapx.GetStr(v, "token"),
				Status: cast.ToInt(v["status"]),
			}
			if ea, exists := v["expired_at"]; exists && ea != nil {
				s := cast.ToString(ea)
				token.ExpiredAt = &s
			}
			tokens = append(tokens, token)
		}
	}
	return tokens, nil
}

// GetClusterOverview 获取集群概览中的 CPU 和内存指标。
func (c *ApiClient) GetClusterOverview(
	ctx context.Context, projectCode, clusterID string,
) (result *ClusterOverview, err error) {
	// 概览走 bk-bcs，PromQL 查询仍走 bcs-api-gateway。两个请求可能并发执行，不能替换原客户端。
	gateway, err := newGateway("bk-bcs", c.user, c.userMode)
	if err != nil {
		return nil, errors.Wrap(err, "init bk-bcs")
	}
	op := gateway.NewOperation(bkapi.OperationConfig{
		Name:   "cluster_overview",
		Method: "GET",
		Path: fmt.Sprintf("/monitor/api/metrics/projects/%s/clusters/%s/overview",
			url.PathEscape(projectCode), url.PathEscape(clusterID)),
	})
	defer metrics.ClientRequest("bcs", op.FullName(), time.Now(), &err)
	ctx, span := apm.StartClientSpan(ctx, "bcs", op.FullName())
	var out clusterOverviewResp
	resp, err := op.SetContext(ctx).SetResult(&out).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, errors.Wrap(err, "request cluster overview")
	}
	defer resp.Body.Close()
	// 保留 HTTP 状态码，供平台侧区分权限不足、网关超时等错误；HTTP 成功后还需校验业务码。
	if !httpresp.IsSuccess(resp) {
		return nil, &MonitorError{StatusCode: resp.StatusCode, Detail: out.Message}
	}
	return out.parse()
}

func (r *clusterOverviewResp) parse() (*ClusterOverview, error) {
	// BCS 概览成功时 result 也可能为 false，以显式返回的业务码为准。
	if r.Code == nil {
		return nil, errors.New("missing cluster overview code")
	}
	if *r.Code != 0 {
		return nil, &apiError{Code: *r.Code, Message: r.Message}
	}
	// 这里只解析数值，保留 BCS 原始单位（核、字节），由调用方按展示需求换算。
	cpu, err := parseOverviewUsage(r.Data.CPU.Total, r.Data.CPU.Request, r.Data.CPU.Used)
	if err != nil {
		return nil, errors.Wrap(err, "parse cpu_usage")
	}
	memory, err := parseOverviewUsage(r.Data.Memory.Total, r.Data.Memory.Request, r.Data.Memory.Used)
	if err != nil {
		return nil, errors.Wrap(err, "parse memory_usage")
	}
	return &ClusterOverview{CPU: cpu, MemoryBytes: memory}, nil
}

// parseOverviewUsage 区分缺失值和真实的零用量，避免返回不完整的概览。
func parseOverviewUsage(total, request, used string) (OverviewUsage, error) {
	// ParseFloat 也能成功解析 NaN 和 Inf，但它们不是有效的资源用量。
	parse := func(raw string) (float64, bool) {
		value, err := strconv.ParseFloat(raw, 64)
		return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
	}
	capacity, ok := parse(total)
	if !ok {
		return OverviewUsage{}, errors.New("missing or invalid total")
	}
	requested, ok := parse(request)
	if !ok {
		return OverviewUsage{}, errors.New("missing or invalid request")
	}
	actual, ok := parse(used)
	if !ok {
		return OverviewUsage{}, errors.New("missing or invalid used")
	}
	return OverviewUsage{Total: capacity, Request: requested, Used: actual}, nil
}

// MonitorQuery 执行 bcs-monitor PromQL Instant Query（POST /v4/monitor/query/api/v1/query）
func (c *ApiClient) MonitorQuery(ctx context.Context, projectCode, promql string) ([]MonitorSample, error) {
	// 与概览接口把项目 Code 放在路径中不同，PromQL 接口通过请求头传递项目身份。
	op := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "query",
			Method: "POST",
			Path:   "/v4/monitor/query/api/v1/query",
		},
		bkapi.OptFormBodyProvider(),
		bkapi.OptSetRequestHeader("X-Tenant-Project-Code", projectCode),
		bkapi.OptSetRequestBody(map[string][]string{"query": {promql}}),
	)

	resp, err := c.handleMonitorOperation(ctx, op)
	if err != nil {
		return nil, errors.Wrapf(err, "bcs monitor query (project=%s)", projectCode)
	}

	// 即时查询的 value 格式为 [时间戳, 数值字符串]，保留有效样本的标签供调用方分组。
	samples := make([]MonitorSample, 0, len(resp.Data.Result))
	for _, item := range resp.Data.Result {
		if len(item.Value) < 2 {
			continue
		}
		val, err := strconv.ParseFloat(cast.ToString(item.Value[1]), 64)
		if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
			continue
		}
		samples = append(samples, MonitorSample{
			Metric: item.Metric,
			Value:  val,
		})
	}
	// 按查询汇总被跳过的异常样本，避免大批量结果逐条刷屏。
	if skipped := len(resp.Data.Result) - len(samples); skipped > 0 {
		log.Warnf(ctx, "BCS monitor query skipped invalid samples (skipped=%d, total=%d, project=%s)",
			skipped, len(resp.Data.Result), projectCode)
	}
	return samples, nil
}

// handleMonitorOperation 发起 bcs-monitor 查询请求并校验 Prometheus 响应格式
func (c *ApiClient) handleMonitorOperation(
	ctx context.Context, apiOperation define.Operation,
) (result *monitorQueryResp, err error) {
	started := time.Now()
	defer metrics.ClientRequest("bcs", apiOperation.FullName(), started, &err)

	ctx, span := apm.StartClientSpan(ctx, "bcs", apiOperation.FullName())
	var out monitorQueryResp
	resp, err := apiOperation.SetContext(ctx).SetResult(&out).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if !httpresp.IsSuccess(resp) {
		errMsg, _ := io.ReadAll(resp.Body)
		return nil, &MonitorError{
			StatusCode: resp.StatusCode,
			ErrorType:  out.ErrorType,
			Detail:     lo.CoalesceOrEmpty(out.Error, string(errMsg)),
		}
	}
	if out.Status != "success" {
		return nil, &MonitorError{StatusCode: resp.StatusCode, ErrorType: out.ErrorType, Detail: out.Error}
	}
	return &out, nil
}

func parseProject(data map[string]any) (*Project, error) {
	if len(data) == 0 {
		return nil, errors.New("bcs project data is empty")
	}
	project := &Project{
		ID:          mapx.GetStr(data, "projectID"),
		Code:        mapx.GetStr(data, "projectCode"),
		Name:        mapx.GetStr(data, "name"),
		Kind:        mapx.GetStr(data, "kind"),
		Description: mapx.GetStr(data, "description"),
		BizID:       mapx.GetStr(data, "businessID"),
		IsOffline:   mapx.GetBool(data, "isOffline"),
	}
	if project.ID == "" {
		return nil, errors.New("bcs project id is empty")
	}
	return project, nil
}
