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

// Package bkci provides api client to devops（蓝盾）
package bkci

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TencentBlueKing/bk-apigateway-sdks/core/bkapi"
	"github.com/TencentBlueKing/bk-apigateway-sdks/core/define"
	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/mitchellh/mapstructure"
	"github.com/pkg/errors"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/httpresp"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/tof"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/apm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
)

var (
	// ObjectNotFound 蓝盾对象不存在（用于 http status code 为 404 的情况）
	ObjectNotFound = errors.New("bkci object not found")
	// ProjectAlreadyExist 蓝盾项目已存在
	ProjectAlreadyExist = errors.New("bkci project already exist")
	// RepoAlreadyExist 蓝盾代码库已存在
	RepoAlreadyExist = errors.New("bkci repo already exist")
	// BuildLogExpired 构建日志已过期
	BuildLogExpired = errors.New("bkci build log expired")
	// BuildLogCleaned 构建日志已清理
	BuildLogCleaned = errors.New("bkci build log cleaned")
	// BuildLogQueryFailed 构建日志查询异常
	BuildLogQueryFailed = errors.New("bkci build log query failed")
)

// 引用自蓝盾
// https://github.com/TencentBlueKing/bk-ci/blob/master/src/backend/ci/core/log/api-log/src/main/kotlin/com/tencent/
// devops/common/log/pojo/enums/LogStatus.kt
const (
	// buildLogStatusSucceed 查询成功，返回的日志内容可直接消费。
	buildLogStatusSucceed = 0
	// buildLogStatusEmpty 日志为空，不会再有可拉取日志，按日志终态处理。
	buildLogStatusEmpty = 1
	// buildLogStatusExpired 日志已过期，对应 BKCI 原始状态码 CLEAN(2)。
	buildLogStatusExpired = 2
	// buildLogStatusCleaned 日志已清理，对应 BKCI 原始状态码 CLOSED(3)。
	buildLogStatusCleaned = 3
	// buildLogStatusFail 查询异常，BKCI 未能正常返回日志结果（BKCI 文档中定义为 999）。
	buildLogStatusFail = 999
)

// ApiClient 蓝盾 API 客户端（用户态）
type ApiClient struct {
	define.BkApiClient
	user auth.User
}

var _ Client = &ApiClient{}

// New 创建 BkciClient，根据配置返回真实客户端或 stub 客户端
func New(user auth.User) (Client, error) {
	// 测试时使用 stub 客户端
	if config.G.Development.UseStubBkCI {
		log.InfoNoContext("use stub bkci client according to config")
		return NewStub(user), nil
	}

	authorization, _ := json.Marshal(map[string]string{
		"bk_username":       user.ID,
		user.Cred.CredKey(): user.Cred.CredValue(),
	})
	client, err := bkapi.NewBkApiClient("devops", bkapi.ClientConfig{
		BkApiUrlTmpl: config.G.BkPlatUrls.BkApiUrlTmpl,
		Stage:        config.G.BkApiStages.BkCI,
		ClientOptions: []define.BkApiClientOption{
			bkapi.OptSetRequestHeader("x-bkapi-authorization", string(authorization)),
			// X-DEVOPS-UID 是蓝盾用户态接口的临时兼容头，部分环境仍用它识别调用用户，值与 bk_username 一致。
			bkapi.OptSetRequestHeader("X-DEVOPS-UID", user.ID),
			tenant.OptBkApiTenantHeader(),
			bkapi.OptJsonResultProvider(),
			bkapi.OptJsonBodyProvider(),
			bkapi.OptTimeout(60 * time.Second),
		},
	})
	if err != nil {
		return nil, err
	}
	return &ApiClient{client, user}, nil
}

// ------------------------------------------ 蓝盾项目相关 API ------------------------------------------

// ListProjects 获取蓝盾项目列表
func (c *ApiClient) ListProjects(ctx context.Context) ([]Project, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_project_list",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/project_list",
		},
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	var projects []Project
	for _, d := range mapx.GetList(result, "data") {
		if p, ok := d.(map[string]any); ok {
			projects = append(projects, Project{
				ID:            mapx.GetStr(p, "projectId"),
				Code:          mapx.GetStr(p, "projectCode"),
				Name:          mapx.GetStr(p, "projectName"),
				Creator:       mapx.GetStr(p, "creator"),
				HasManagePerm: mapx.GetBool(p, "managePermission"),
			})
		}
	}

	return projects, nil
}

// GetProject 获取蓝盾项目（通过项目 Code）
func (c *ApiClient) GetProject(ctx context.Context, projectCode string) (*Project, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_project_get",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectCode}",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectCode": projectCode,
		}),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	var enabled *bool
	if v, ok := mapx.Get(result, "data.enabled", nil).(bool); ok {
		enabled = &v
	}
	return &Project{
		ID: mapx.GetStr(result, "data.projectId"),
		// 以蓝盾返回的项目 Code 为准，多租户蓝盾的 Code 带租户前缀
		Code:    cmp.Or(mapx.GetStr(result, "data.projectCode"), projectCode),
		Name:    mapx.GetStr(result, "data.projectName"),
		Creator: mapx.GetStr(result, "data.creator"),
		Enabled: enabled,
	}, nil
}

// SetProjectEnabled 启用或停用蓝盾项目（通过项目 Code）
//
// 蓝盾不校验项目当前状态，重复设置为同一状态不会报错。
// 蓝盾停用项目时会同时停用同名制品库项目
func (c *ApiClient) SetProjectEnabled(ctx context.Context, projectCode string, enabled bool) error {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_project_enable",
			Method: "PUT",
			Path:   "/v4/apigw-user/projects/project/{projectCode}/enable",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectCode": projectCode,
		}),
	).SetQueryParams(map[string]string{"enabled": strconv.FormatBool(enabled)})

	return c.handleOperationWithoutResult(ctx, apiOperation)
}

// CreateProject 创建蓝盾项目
// 注意：社区版不需要 obsProductID & obsProductName
func (c *ApiClient) CreateProject(
	ctx context.Context,
	projectCode, obsProductID, obsProductName string,
	userOrg *tof.Organization,
) error {
	// 构建请求体
	body := map[string]any{
		"projectName": projectCode,
		"englishName": projectCode,
		// projectType、description 为默认值，且蓝盾侧不能为空。
		// projectType = 5 表示 支撑产品
		"projectType": "5",
		"description": "蓝鲸服务治理",
	}
	// 仅当运营产品 ID 与名称均非空时才设置（社区版无这些信息）
	if obsProductID != "" && obsProductName != "" {
		body["productId"] = obsProductID
		body["productName"] = obsProductName
	}
	// 仅当有提供用户组织信息时，才设置相应的参数
	if userOrg != nil {
		body["bgId"] = userOrg.BgID
		body["bgName"] = userOrg.BgName
		body["deptId"] = userOrg.DeptID
		body["deptName"] = userOrg.DeptName
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_project_create",
			Method: "POST",
			Path:   "/v4/apigw-user/projects/project_create",
		},
		bkapi.OptSetRequestBody(body),
	)

	return c.handleOperationWithoutResult(ctx, apiOperation)
}

// ------------------------------------------ 蓝盾代码库 & OAuth API ------------------------------------------

// ListOAuthGitProjects 获取用户有 OAuth 授权给蓝盾的 Git 项目列表
func (c *ApiClient) ListOAuthGitProjects(ctx context.Context, projectCode, keyword string) ([]GitProject, error) {
	params := map[string]string{"projectId": projectCode}
	if keyword != "" {
		params["search"] = keyword
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v2_user_git_get_project",
			Method: "GET",
			Path:   "/v2/apigw-user/git/getProject",
		},
	).SetQueryParams(params)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	var projects []GitProject
	for _, d := range mapx.GetList(result, "data.project") {
		if p, ok := d.(map[string]any); ok {
			projects = append(projects, GitProject{
				ID:    mapx.GetStr(p, "id"),
				Name:  mapx.GetStr(p, "name"),
				Alias: mapx.GetStr(p, "nameWithNameSpace"),
				Url:   mapx.GetStr(p, "httpUrl"),
			})
		}
	}

	return projects, nil
}

// GetOAuthUrl 获取用户授权 Git 项目给蓝盾的 OAuth 授权地址
func (c *ApiClient) GetOAuthUrl(ctx context.Context, projectCode string) (string, error) {
	apiOperation := c.NewOperation(
		// 与 ListOAuthGitProjects 共用一个 API，但是获取的不同数据字段（当 Git 项目列表为空时，会提示用户进行授权）
		bkapi.OperationConfig{
			Name:   "v2_user_git_get_project",
			Method: "GET",
			Path:   "/v2/apigw-user/git/getProject",
		},
	).SetQueryParams(map[string]string{"projectId": projectCode})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return "", err
	}

	return mapx.GetStr(result, "data.url"), nil
}

// ------------------------------------------ 蓝盾凭证管理 API ------------------------------------------

// CreateCredential 创建蓝盾凭证（USERNAME_PASSWORD 类型）
func (c *ApiClient) CreateCredential(
	ctx context.Context, projectCode, credentialID, credentialDesc, username, password string,
) error {
	body := map[string]string{
		"credentialType":   "USERNAME_PASSWORD",
		"credentialId":     credentialID,
		"credentialName":   credentialID,
		"credentialRemark": credentialDesc,
		"v1":               username,
		"v2":               password,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_credential_create",
			Method: "POST",
			Path:   "v4/apigw-user/projects/{projectId}/credentials/credential",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
		bkapi.OptSetRequestBody(body),
	)

	return c.handleOperationWithoutResult(ctx, apiOperation)
}

// CredentialExists 蓝盾凭证是否存在
func (c *ApiClient) CredentialExists(ctx context.Context, projectCode, credentialID string) (bool, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_credential_get",
			Method: "GET",
			Path:   "v4/apigw-user/projects/{projectId}/credentials/credential",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	).SetQueryParams(map[string]string{"credentialId": credentialID})

	err := c.handleOperationWithoutResult(ctx, apiOperation)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ObjectNotFound), forbiddenError(err):
		return false, nil
	default:
		return false, errors.Wrapf(err, "get bkci credential %s in project %s", credentialID, projectCode)
	}
}

// UpdateCredential 更新蓝盾凭证（USERNAME_PASSWORD 类型）
func (c *ApiClient) UpdateCredential(
	ctx context.Context, projectCode, credentialID, credentialDesc, username, password string,
) error {
	body := map[string]string{
		"credentialType":   "USERNAME_PASSWORD",
		"credentialName":   credentialID,
		"credentialRemark": credentialDesc,
		"v1":               username,
		"v2":               password,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_credential_edit",
			Method: "PUT",
			Path:   "v4/apigw-user/projects/{projectId}/credentials/credential",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
		bkapi.OptSetRequestBody(body),
	).SetQueryParams(map[string]string{"credentialId": credentialID})

	if err := c.handleOperationWithoutResult(ctx, apiOperation); err != nil {
		return errors.Wrapf(err, "update bkci credential %s in project %s", credentialID, projectCode)
	}
	return nil
}

// CreateAccessTokenCredential 创建蓝盾 AccessToken 类型凭证（v1 为 token）
func (c *ApiClient) CreateAccessTokenCredential(
	ctx context.Context, projectCode, credentialID, credentialDesc, token string,
) error {
	body := map[string]string{
		"credentialType":   "ACCESSTOKEN",
		"credentialId":     credentialID,
		"credentialName":   credentialID,
		"credentialRemark": credentialDesc,
		"v1":               token,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_credential_create",
			Method: "POST",
			Path:   "v4/apigw-user/projects/{projectId}/credentials/credential",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
		bkapi.OptSetRequestBody(body),
	)

	return c.handleOperationWithoutResult(ctx, apiOperation)
}

// DeleteCredential 删除蓝盾凭证；凭证不存在时返回 ObjectNotFound
func (c *ApiClient) DeleteCredential(ctx context.Context, projectCode, credentialID string) error {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_credential_delete",
			Method: "DELETE",
			Path:   "v4/apigw-user/projects/{projectId}/credentials/credential",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	).SetQueryParams(map[string]string{"credentialId": credentialID})

	if err := c.handleOperationWithoutResult(ctx, apiOperation); err != nil {
		return errors.Wrapf(err, "delete bkci credential %s in project %s", credentialID, projectCode)
	}
	return nil
}

// ------------------------------------------ 蓝盾第三方构建机 API ------------------------------------------

// ListThirdPartyAgentNodes 获取项目下的第三方构建机节点列表
func (c *ApiClient) ListThirdPartyAgentNodes(ctx context.Context, projectCode string) ([]AgentNode, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_node_list",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/environment/third_part_agent_nodes",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, errors.Wrapf(err, "list bkci third party agent nodes in project %s", projectCode)
	}

	var nodes []AgentNode
	for _, d := range mapx.GetList(result, "data") {
		n, ok := d.(map[string]any)
		if !ok {
			return nil, errors.New("invalid agent node data (not map[string]any type)")
		}
		nodes = append(nodes, parseAgentNode(n))
	}
	return nodes, nil
}

// GetThirdPartyAgentNodeStatus 获取第三方构建机节点状态；节点不存在时返回 ObjectNotFound
func (c *ApiClient) GetThirdPartyAgentNodeStatus(
	ctx context.Context, projectCode, nodeHashID string,
) (*AgentNodeStatus, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_node_status",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/environment/third_part_agent_node_status",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	).SetQueryParams(map[string]string{"nodeHashId": nodeHashID})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, errors.Wrapf(err, "get bkci agent node %s status in project %s", nodeHashID, projectCode)
	}

	// 节点不存在时蓝盾不一定返回 404，data 为 null 或缺少 nodeHashId 同样视为不存在。
	// 不能用 mapx.GetMap，它遇到 null 会 panic
	data, _ := result["data"].(map[string]any)
	if mapx.GetStr(data, "nodeHashId") == "" {
		return nil, errors.Wrapf(ObjectNotFound, "agent node %s in project %s", nodeHashID, projectCode)
	}
	return &AgentNodeStatus{
		AgentNode:   parseAgentNode(data),
		AgentHashID: mapx.GetStr(data, "agentHashId"),
		CanUse:      cast.ToBool(mapx.Get(data, "canUse", false)),
	}, nil
}

// parseAgentNode 解析列表与状态接口共有的节点字段。
// 两个接口的 nodeStatus、nodeType 口径不同（状态接口返回中文文案），因此在线只看 agentStatus
func parseAgentNode(n map[string]any) AgentNode {
	return AgentNode{
		NodeHashID:  mapx.GetStr(n, "nodeHashId"),
		DisplayName: mapx.GetStr(n, "displayName"),
		Hostname:    mapx.GetStr(n, "name"),
		IP:          mapx.GetStr(n, "ip"),
		OSName:      mapx.GetStr(n, "osName"),
		AgentOnline: cast.ToBool(mapx.Get(n, "agentStatus", false)),
	}
}

// ------------------------------------------ 蓝盾流水线 API ------------------------------------------

// ListPipelines 获取流水线列表
// 注意：该结构提供的 Pipeline 中 Variables 字段为空，如有需要可通过 GetPipeline 获取
func (c *ApiClient) ListPipelines(
	ctx context.Context, projectCode, keyword string, page, pageSize int64,
) (int64, []Pipeline, error) {
	params := map[string]string{
		"page":     cast.ToString(page),
		"pageSize": cast.ToString(pageSize),
	}
	// 支持按照名称搜索
	if keyword != "" {
		params["pipelineName"] = keyword
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_pipeline_paging_search_by_name",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/pipelines/paging_search_by_name",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	).SetQueryParams(params)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return 0, nil, err
	}

	// 获取总流水线数量
	total := cast.ToInt64(mapx.Get(result, "data.count", 0))
	// 转换成 Pipeline 列表
	var pipelines []Pipeline
	for _, d := range mapx.GetList(result, "data.records") {
		p, ok := d.(map[string]any)
		if !ok {
			return 0, nil, errors.New("invalid pipeline data (not map[string]any type)")
		}
		// 组装数据
		pipelines = append(pipelines, Pipeline{
			ID:          mapx.GetStr(p, "pipelineId"),
			Name:        mapx.GetStr(p, "pipelineName"),
			Description: mapx.GetStr(p, "pipelineDesc"),
			Version:     cast.ToInt64(mapx.Get(p, "version", 0)),
			Creator:     mapx.GetStr(p, "creator"),
			Updater:     mapx.GetStr(p, "lastModifyUser"),
			CreatedAt:   time.UnixMilli(cast.ToInt64(mapx.Get(p, "createTime", 0))),
			UpdatedAt:   time.UnixMilli(cast.ToInt64(mapx.Get(p, "updateTime", 0))),
		})
	}

	return total, pipelines, nil
}

// GetPipeline 获取流水线详情
func (c *ApiClient) GetPipeline(ctx context.Context, projectCode, pipelineID string) (*Pipeline, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_pipeline_get",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/pipelines/pipeline",
		},
		bkapi.OptSetRequestPathParams(
			map[string]string{"projectId": projectCode},
		),
	).SetQueryParams(map[string]string{"pipelineId": pipelineID})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	pipelineDetail := mapx.GetMap(result, "data")
	variables, err := parsePipelineVariables(pipelineDetail)
	if err != nil {
		return nil, errors.Wrap(err, "parse pipeline variables")
	}

	// 由于蓝盾流水线的详情（Retrieve）接口可用字段较少，缺失部分信息（如：更新人，创建/更新时间等）
	// 因此采用 list 接口获取基本信息 + retrieve 接口获取变量并组装到一起的方式实现 GetPipeline
	pipelineName := mapx.GetStr(pipelineDetail, "name")
	pipeline, err := c.getPipelineByName(ctx, projectCode, pipelineName)
	if err != nil {
		return nil, err
	}
	pipeline.Variables = variables

	return pipeline, nil
}

// getPipelineByName 通过名称获取流水线（不含变量信息）
func (c *ApiClient) getPipelineByName(ctx context.Context, projectCode, pipelineName string) (*Pipeline, error) {
	_, pipelines, err := c.ListPipelines(ctx, projectCode, pipelineName, 1, 1)
	if err != nil {
		return nil, errors.Wrapf(err, "list pipelines with name %s", pipelineName)
	}
	if len(pipelines) == 0 {
		return nil, errors.Errorf("pipeline with name %s in project %s not found", pipelineName, projectCode)
	}

	return &pipelines[0], nil
}

// CreatePipeline 创建蓝盾流水线，返回流水线 ID（p-[a-z0-9]{32}）
func (c *ApiClient) CreatePipeline(
	ctx context.Context,
	projectCode, name, description string,
	stages []map[string]any,
) (string, error) {
	body := map[string]any{
		"name":            name,
		"desc":            description,
		"stages":          stages,
		"pipelineCreator": c.user.ID,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_pipeline_create",
			Method: "POST",
			Path:   "/v4/apigw-user/projects/{projectId}/pipelines/pipeline",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
		bkapi.OptSetRequestBody(body),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return "", err
	}

	// 从响应中提取流水线 ID
	pipelineID := mapx.GetStr(result, "data.id")
	return pipelineID, nil
}

// UpdatePipeline 更新蓝盾流水线
func (c *ApiClient) UpdatePipeline(
	ctx context.Context,
	projectCode, pipelineID, name, description string,
	stages []map[string]any,
) error {
	if projectCode == "" {
		return errors.New("projectCode is required to update bkci pipeline")
	}
	if pipelineID == "" {
		return errors.New("pipelineID is required to update bkci pipeline")
	}
	if name == "" {
		return errors.New("pipeline name is required to update bkci pipeline")
	}
	if len(stages) == 0 {
		return errors.New("pipeline stages are required to update bkci pipeline")
	}

	// body 只承载流水线 Model（name/desc/stages），pipelineId 通过 QueryParam 传递
	body := map[string]any{
		"name":   name,
		"desc":   description,
		"stages": stages,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_pipeline_edit",
			Method: "PUT",
			Path:   "/v4/apigw-user/projects/{projectId}/pipelines/pipeline",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
		bkapi.OptSetRequestBody(body),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
	})

	if err := c.handleOperationWithoutResult(ctx, apiOperation); err != nil {
		return errors.Wrapf(err, "update bkci pipeline %s in project %s", pipelineID, projectCode)
	}
	return nil
}

// DeletePipeline 删除蓝盾流水线；流水线不存在时返回 ObjectNotFound
func (c *ApiClient) DeletePipeline(ctx context.Context, projectCode, pipelineID string) error {
	if projectCode == "" {
		return errors.New("projectCode is required to delete bkci pipeline")
	}
	if pipelineID == "" {
		return errors.New("pipelineID is required to delete bkci pipeline")
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_pipeline_delete",
			Method: "DELETE",
			Path:   "/v4/apigw-user/projects/{projectId}/pipelines/pipeline",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
	})

	if err := c.handleOperationWithoutResult(ctx, apiOperation); err != nil {
		return errors.Wrapf(err, "delete bkci pipeline %s in project %s", pipelineID, projectCode)
	}
	return nil
}

// CreatePipelineBuild 创建蓝盾流水线构建，返回构建引用信息（包含构建 ID: b-[a-z0-9]{32}）
func (c *ApiClient) CreatePipelineBuild(
	ctx context.Context, projectCode, pipelineID string, pipelineParams map[string]string,
) (*PipelineBuildReference, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_build_start",
			Method: "POST",
			Path:   "/v4/apigw-user/projects/{projectId}/build_start",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
		bkapi.OptSetRequestQueryParams(map[string]string{
			"pipelineId": pipelineID,
		}),
		bkapi.OptSetRequestBody(pipelineParams),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	// 从响应中提取构建信息
	return &PipelineBuildReference{
		ID:  mapx.GetStr(result, "data.id"),
		Num: cast.ToString(mapx.Get(result, "data.num", "")),
	}, nil
}

// GetPipelineBuildState 获取蓝盾流水线构建状态
func (c *ApiClient) GetPipelineBuildState(
	ctx context.Context, projectCode, pipelineID, buildID string,
) (*PipelineBuildState, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_build_status",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/build_status",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
		"buildId":    buildID,
	})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	// 提取 variables 字段
	variables := map[string]string{}
	if vars := mapx.GetMap(result, "data.variables"); vars != nil {
		for k, v := range vars {
			variables[k] = cast.ToString(v)
		}
	}

	// 组装流水线构建状态
	return &PipelineBuildState{
		PipelineID:  pipelineID,
		BuildID:     buildID,
		BuildNum:    cast.ToString(mapx.Get(result, "data.buildNum", "")),
		UserID:      mapx.GetStr(result, "data.userId"),
		Status:      mapx.GetStr(result, "data.status"),
		StartTime:   cast.ToInt64(mapx.Get(result, "data.startTime", 0)),
		EndTime:     cast.ToInt64(mapx.Get(result, "data.endTime", 0)),
		TotalTime:   cast.ToInt64(mapx.Get(result, "data.totalTime", 0)),
		ExecuteTime: cast.ToInt64(mapx.Get(result, "data.executeTime", 0)),
		Variables:   variables,
	}, nil
}

// ------------------------------------------ 蓝盾代码库管理 API ------------------------------------------

// ListRepository 获取蓝盾仓库列表
// repoType 可选值："", CODE_SVN, CODE_GIT, CODE_GITLAB, GITHUB, CODE_TGIT, CODE_P4
func (c *ApiClient) ListRepository(
	ctx context.Context, projectCode, repoType string, page, pageSize int64,
) (int64, []Repository, error) {
	params := map[string]string{
		"page":     cast.ToString(page),
		"pageSize": cast.ToString(pageSize),
	}
	if repoType != "" {
		params["repositoryType"] = repoType
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_repository_list",
			Method: "GET",
			Path:   "/v4/apigw-user/repositories/projects/{projectId}/repository_info_list",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(params)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return 0, nil, err
	}

	// 获取总仓库数量
	total := cast.ToInt64(mapx.Get(result, "data.count", 0))
	// 转换成 Repository 列表
	var repositories []Repository
	for _, d := range mapx.GetList(result, "data.records") {
		r, ok := d.(map[string]any)
		if !ok {
			return 0, nil, errors.New("invalid repository data (not map[string]any type)")
		}
		// 组装数据
		repositories = append(repositories, Repository{
			ID:        mapx.GetStr(r, "repositoryHashId"),
			Alias:     mapx.GetStr(r, "aliasName"),
			Url:       mapx.GetStr(r, "url"),
			Type:      mapx.GetStr(r, "type"),
			UpdatedAt: time.Unix(cast.ToInt64(mapx.Get(r, "updatedTime", 0)), 0),
		})
	}

	return total, repositories, nil
}

// GetRepository 获取蓝盾代码库详情
func (c *ApiClient) GetRepository(
	ctx context.Context, projectCode, repoHashID string,
) (*Repository, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_repository_get",
			Method: "GET",
			Path:   "/v4/apigw-user/repositories/projects/{projectId}/repository/{repositoryId}",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId":    projectCode,
			"repositoryId": repoHashID,
		}),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	// 解析代码库数据。
	// 详情接口 v4_user_repository_get 返回多态 Repository VO：hash id 字段为 repoHashId、仓库类型在 scmCode
	// （如 CODE_TGIT），没有 type / updatedTime 字段；不同蓝盾版本可能返回与列表接口同构的
	// repositoryHashId / type，逐字段兜底，hash id 最终回退到入参
	return &Repository{
		ID: cmp.Or(
			mapx.GetStr(result, "data.repoHashId"),
			mapx.GetStr(result, "data.repositoryHashId"),
			repoHashID,
		),
		Alias:     mapx.GetStr(result, "data.aliasName"),
		Url:       mapx.GetStr(result, "data.url"),
		Type:      cmp.Or(mapx.GetStr(result, "data.type"), mapx.GetStr(result, "data.scmCode")),
		UpdatedAt: time.Unix(cast.ToInt64(mapx.Get(result, "data.updatedTime", 0)), 0),
	}, nil
}

// CreateRepository 创建蓝盾代码库，返回代码库 Hash ID
func (c *ApiClient) CreateRepository(
	ctx context.Context, projectCode string, opts CreateRepositoryOptions,
) (string, error) {
	body := map[string]any{
		"@type":       opts.RepoType,
		"aliasName":   opts.Alias,
		"url":         opts.URL,
		"projectName": opts.Alias,
		"userName":    c.user.ID,
		"authType":    repoAuthTypeOf(opts),
		"scmCode":     opts.RepoType,
		// OAUTH 是不需要指定凭证的，但是蓝盾 API 有做检查
		"credentialId": opts.CredentialID,
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_repository_create",
			Method: "POST",
			Path:   "/v4/apigw-user/repositories/projects/{projectId}/repository",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
		bkapi.OptSetRequestBody(body),
	)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return "", err
	}

	// 从响应中提取代码库 ID
	repoID := mapx.GetStr(result, "data.hashId")
	return repoID, nil
}

// ListRepositoryBranches 获取代码库分支列表
func (c *ApiClient) ListRepositoryBranches(
	ctx context.Context, projectCode, repositoryID, repositoryType, search string, page, pageSize int64,
) ([]RepositoryRef, error) {
	params := map[string]string{
		"repositoryId":   repositoryID,
		"repositoryType": repositoryType,
		"page":           cast.ToString(page),
		"pageSize":       cast.ToString(pageSize),
	}
	if search != "" {
		params["search"] = search
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_repository_branches",
			Method: "GET",
			Path:   "/v4/apigw-user/repositories/projects/{projectId}/repository/branches",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(params)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	return parseRepositoryRefs(mapx.GetList(result, "data"))
}

// ListRepositoryTags 获取代码库标签列表
func (c *ApiClient) ListRepositoryTags(
	ctx context.Context, projectCode, repositoryID, repositoryType, search string, page, pageSize int64,
) ([]RepositoryRef, error) {
	params := map[string]string{
		"repositoryId":   repositoryID,
		"repositoryType": repositoryType,
		"page":           cast.ToString(page),
		"pageSize":       cast.ToString(pageSize),
	}
	if search != "" {
		params["search"] = search
	}

	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_repository_tags",
			Method: "GET",
			Path:   "/v4/apigw-user/repositories/projects/{projectId}/repository/tags",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(params)

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	return parseRepositoryRefs(mapx.GetList(result, "data"))
}

// ------------------------------------------ 蓝盾构建日志 API ------------------------------------------

// GetInitBuildLog 获取构建日志初始内容，首屏日志拉取，具体返回日志数量由bkci决定，请求不能传递需要拉取数量
// 根据返回 hasMore 和 finished 确定是否根据getMore接口再次拉取
func (c *ApiClient) GetInitBuildLog(
	ctx context.Context, projectCode, pipelineID, buildID string,
) (*BuildLog, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_log_init",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/logs/init_logs",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
		"buildId":    buildID,
	})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	buildLog, err := parseBuildLog(ctx, result)
	if err != nil {
		return nil, errors.Wrap(err, "parse init build log")
	}
	return buildLog, nil
}

// GetMoreBuildLogs 获取指定行号之后的构建日志（增量拉取，用于 SSE 续传）。
// batchSize 由调用方控制查询窗口，客户端内部会映射为 BKCI 的 end=start+batchSize 参数
func (c *ApiClient) GetMoreBuildLogs(
	ctx context.Context, projectCode, pipelineID, buildID string, start, batchSize int64,
) (*BuildLog, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_log_more",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/logs/more_logs",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
		"buildId":    buildID,
		"start":      cast.ToString(start),
		"end":        cast.ToString(start + batchSize),
		// 是否正序输出
		"fromStart": "true",
	})

	result, err := c.handleOperation(ctx, apiOperation)
	if err != nil {
		return nil, err
	}

	buildLog, err := parseBuildLog(ctx, result)
	if err != nil {
		return nil, errors.Wrap(err, "parse incremental build log")
	}
	return buildLog, nil
}

// DownloadBuildLogs 下载构建日志原始流（适用于下载场景）
func (c *ApiClient) DownloadBuildLogs(
	ctx context.Context, projectCode, pipelineID, buildID string,
) (io.ReadCloser, error) {
	apiOperation := c.NewOperation(
		bkapi.OperationConfig{
			Name:   "v4_user_log_download",
			Method: "GET",
			Path:   "/v4/apigw-user/projects/{projectId}/logs/download_logs",
		},
		bkapi.OptSetRequestPathParams(map[string]string{
			"projectId": projectCode,
		}),
		bkapi.OptSetRequestHeader("Content-Type", "application/json"),
	).SetQueryParams(map[string]string{
		"pipelineId": pipelineID,
		"buildId":    buildID,
	})

	return c.handleStreamOperation(ctx, apiOperation)
}

// parseBuildLog 从 BKCI 响应中解析构建日志
func parseBuildLog(ctx context.Context, result map[string]any) (*BuildLog, error) {
	rawData, exists := result["data"]
	if !exists || rawData == nil {
		return &BuildLog{}, nil
	}

	data, ok := rawData.(map[string]any)
	if !ok {
		return nil, errors.Errorf("bkci build log payload data invalid type: %T", rawData)
	}

	var buildLog BuildLog
	if err := mapstructure.Decode(data, &buildLog); err != nil {
		log.Errorf(ctx, "parse build log failed: %v", err)
		return nil, errors.Wrap(err, "decode build log payload")
	}

	switch buildLog.Status {
	case buildLogStatusSucceed, buildLogStatusEmpty:
		return &buildLog, nil
	case buildLogStatusExpired:
		return nil, wrapBuildLogStatusError(BuildLogExpired, buildLog.Message)
	case buildLogStatusCleaned:
		return nil, wrapBuildLogStatusError(BuildLogCleaned, buildLog.Message)
	case buildLogStatusFail:
		return nil, wrapBuildLogStatusError(BuildLogQueryFailed, buildLog.Message)
	default:
		return nil, errors.Errorf(
			"bkci build log returned unknown status: %d, message: %s",
			buildLog.Status, buildLog.Message,
		)
	}
}

func wrapBuildLogStatusError(base error, message string) error {
	if message == "" {
		return base
	}
	return errors.Wrap(base, message)
}

// handleOperation 发起请求并检查结果，返回响应体 & 错误
func (c *ApiClient) handleOperation(
	ctx context.Context, apiOperation define.Operation,
) (result map[string]any, err error) {
	started := time.Now()
	opName := apiOperation.FullName()
	defer metrics.ClientRequest("bkci", apiOperation.FullName(), started, &err)

	ctx, span := apm.StartClientSpan(ctx, "bkci", opName)
	resp, err := apiOperation.SetContext(ctx).SetResult(&result).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// HTTP 状态码检查
	// 404 错误 -> 蓝盾资源不存在
	if resp.StatusCode == http.StatusNotFound {
		return nil, ObjectNotFound
	}
	// 根据返回码判断是否失败
	// 蓝鲸网关错误码字段是 Code，蓝盾错误码字段是 Status
	code, status := cast.ToInt(result["code"]), cast.ToInt(result["status"])
	// 针对特定的蓝盾错误码，抛出特定的错误
	switch status {
	case projectNameExistStatus:
		return nil, ProjectAlreadyExist
	case repoAliasExistStatus:
		return nil, RepoAlreadyExist
	}

	requestID := cmp.Or(resp.Header.Get(bkapiRequestIDHeader), mapx.GetStr(result, "requestId"))

	// 其他 HTTP 错误 -> 蓝盾 API 错误（从 result 中多字段兜底提取 message）
	if !httpresp.IsSuccess(resp) {
		apiErr := newHTTPError(opName, resp.StatusCode, result)
		apiErr.RequestID = requestID
		return nil, apiErr
	}

	// 业务错误（HTTP 200 但 code/status 非零）-> 蓝盾 API 错误
	if code != 0 || status != 0 {
		apiErr := newBusinessError(opName, code, status, result)
		apiErr.RequestID = requestID
		return nil, apiErr
	}
	return result, nil
}

// bkapiRequestIDHeader 蓝鲸 API 网关返回的请求 ID 响应头
const bkapiRequestIDHeader = "X-Bkapi-Request-Id"

// APIError 蓝盾 API 调用返回的错误（HTTP 非 2xx，或 HTTP 200 但业务错误码非零）
type APIError struct {
	// OpName 网关资源名
	OpName string
	// HTTPStatus HTTP 状态码
	HTTPStatus int
	// Code 网关错误码
	Code int
	// Status 蓝盾错误码
	Status int
	// Message 蓝盾或网关返回的原始错误信息
	Message string
	// RequestID 网关请求 ID
	RequestID string
}

func (e *APIError) Error() string {
	if e.HTTPStatus < http.StatusOK || e.HTTPStatus >= http.StatusMultipleChoices {
		return fmt.Sprintf(
			"call bkci api %s failed, status code: %d, message: %s", e.OpName, e.HTTPStatus, e.Message,
		)
	}
	return fmt.Sprintf(
		"call bkci api %s failed, code: %d, status: %d, message: %s", e.OpName, e.Code, e.Status, e.Message,
	)
}

// newHTTPError 构造 HTTP 非 2xx 场景的错误
func newHTTPError(opName string, statusCode int, result map[string]any) *APIError {
	return &APIError{OpName: opName, HTTPStatus: statusCode, Message: extractErrorMessage(result)}
}

// newBusinessError 构造 HTTP 200 但业务错误码非零的错误
func newBusinessError(opName string, code, status int, result map[string]any) *APIError {
	return &APIError{
		OpName:     opName,
		HTTPStatus: http.StatusOK,
		Code:       code,
		Status:     status,
		Message:    extractErrorMessage(result),
	}
}

// forbiddenError 蓝盾 API 是否以 403（无权限）拒绝。
// 兼容两种形态：HTTP 403，以及 HTTP 200 但业务 status=403（如下载日志接口）。
func forbiddenError(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.HTTPStatus == http.StatusForbidden || apiErr.Status == http.StatusForbidden
}

// handleStreamOperation 发起请求并返回原始响应流，适用于文件下载场景。
// 按 Content-Type 分流：JSON 响应按业务信封解析（HTTP 200 也可能是 status=403）；
// 非 JSON（如 octet-stream / text/plain）直接作为日志流转发。
func (c *ApiClient) handleStreamOperation(
	ctx context.Context,
	apiOperation define.Operation,
) (body io.ReadCloser, err error) {
	started := time.Now()
	opName := apiOperation.FullName()
	defer metrics.ClientRequest("bkci", apiOperation.FullName(), started, &err)

	ctx, span := apm.StartClientSpan(ctx, "bkci", opName)
	resp, err := apiOperation.SetContext(ctx).Request()
	defer apm.EndClientSpan(span, resp, &err)
	if err != nil {
		return nil, err
	}

	// HTTP 状态码检查
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ObjectNotFound
	}
	if !httpresp.IsSuccess(resp) {
		errMsg, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, errors.Errorf(
			"call bkci api %s failed, status code: %d, err: %s", opName, resp.StatusCode, errMsg,
		)
	}

	if isJSONContentType(resp.Header.Get("Content-Type")) {
		return readJSONStreamResponse(opName, resp)
	}
	return resp.Body, nil
}

// isJSONContentType 判断响应是否应按 JSON 业务信封处理
func isJSONContentType(contentType string) bool {
	if contentType == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return strings.Contains(strings.ToLower(contentType), "json")
	}
	return strings.EqualFold(mediaType, "application/json") || strings.HasSuffix(mediaType, "+json")
}

// readJSONStreamResponse 读取 JSON 响应体：业务 code/status 非零时返回 APIError，否则退回原文流
func readJSONStreamResponse(opName string, resp *http.Response) (io.ReadCloser, error) {
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.Wrapf(err, "read bkci api %s json response", opName)
	}

	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, errors.Wrapf(err, "decode bkci api %s json response", opName)
	}

	code, status := cast.ToInt(result["code"]), cast.ToInt(result["status"])
	if code != 0 || status != 0 {
		requestID := cmp.Or(resp.Header.Get(bkapiRequestIDHeader), mapx.GetStr(result, "requestId"))
		apiErr := newBusinessError(opName, code, status, result)
		apiErr.RequestID = requestID
		return nil, apiErr
	}

	// 极少见：声明为 JSON 且业务成功。仍把原文交回，避免静默丢数据。
	return io.NopCloser(bytes.NewReader(raw)), nil
}

// handleOperationWithoutResult 发起请求，忽略返回数据但仍处理错误
// 本方法是 handleOperation 的简化版本，用于不需要返回数据的场景（如：Delete 操作）
func (c *ApiClient) handleOperationWithoutResult(ctx context.Context, apiOperation define.Operation) error {
	_, err := c.handleOperation(ctx, apiOperation)
	return err
}

// repoAuthTypeOf 无凭证为 OAuth，有凭证按地址协议取 HTTP / HTTPS
func repoAuthTypeOf(opts CreateRepositoryOptions) string {
	if opts.CredentialID == "" {
		return repoAuthTypeOAuth
	}
	if strings.HasPrefix(strings.ToLower(opts.URL), "http://") {
		return repoAuthTypeHTTP
	}
	return repoAuthTypeHTTPS
}
