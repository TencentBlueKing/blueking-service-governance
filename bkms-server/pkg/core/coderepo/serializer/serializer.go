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

// Package serializer 代码库接口的 Gin Input/Output 结构体
package serializer

import (
	"regexp"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
)

// workspaceIDPattern 工作空间 ID 校验规则
var workspaceIDPattern = regexp.MustCompile("^[a-z]([a-z0-9-]*[a-z0-9])?$")

func init() {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		if err := v.RegisterValidation("workspace_id", func(fl validator.FieldLevel) bool {
			return workspaceIDPattern.MatchString(fl.Field().String())
		}); err != nil {
			panic("failed to register workspace_id validator: " + err.Error())
		}
	}
}

// WorkspaceURIInput 路径参数
type WorkspaceURIInput struct {
	WorkspaceID string `uri:"workspaceID" binding:"required,min=1,max=27,workspace_id"`
}

// RepositoryInput 代码库配置
type RepositoryInput struct {
	// 代码源名称，即配置 sourceProviders 中的 name
	Type string `json:"type" binding:"required,max=32"`
	// 仓库 HTTP(S) 地址，以 .git 结尾
	RepoURL string `json:"repoURL" binding:"required,max=512,url"`
	// 代码库别名，仅bkci_git 方式使用
	RepoAlias string `json:"repoAlias" binding:"omitempty,max=256"`
	// 仓库账号，仅 bare_git 方式使用，公开仓库不填
	Username string `json:"username" binding:"omitempty,max=128"`
	// 仓库密码，仅 bare_git 方式使用，账号不变时不传则沿用已保存的
	Password string `json:"password" binding:"omitempty,max=256"`
}

// ToSpec 转为保存参数
func (in RepositoryInput) ToSpec(workspaceID string) coderepo.SaveSpec {
	return coderepo.SaveSpec{
		WorkspaceID: workspaceID,
		Provider:    in.Type,
		URL:         in.RepoURL,
		Alias:       in.RepoAlias,
		Username:    in.Username,
		Password:    in.Password,
	}
}

// ConnectivityTestInput 连通性测试请求
type ConnectivityTestInput struct {
	RepositoryInput
}

// ListRefsInput 查询分支或 Tag 请求
type ListRefsInput struct {
	RepositoryInput
	// 引用类型：branch 分支 / tag Tag
	Kind string `json:"kind" binding:"required,oneof=branch tag"`
	// 名称关键字，忽略大小写
	Search string `json:"search" binding:"omitempty,max=128"`
	// 页码，最小为 1
	Page int64 `json:"page" binding:"required,min=1"`
	// 每页数量
	PageSize int64 `json:"pageSize" binding:"required,oneof=5 10 20 50 100"`
}

// ToQuery 转为查询参数
func (in ListRefsInput) ToQuery() sourcectl.RefsQuery {
	return sourcectl.RefsQuery{
		Kind: sourcectl.RefKind(in.Kind), Search: in.Search, Page: in.Page, PageSize: in.PageSize,
	}
}

// RefOutput 分支或 Tag
type RefOutput struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	SHA     string `json:"sha"`
	LinkURL string `json:"linkUrl"`
}

// ListRefsOutput 查询分支或 Tag 响应
type ListRefsOutput struct {
	Data []*RefOutput `json:"data"`
}

// NewListRefsOutput 生成响应
func NewListRefsOutput(refs []sourcectl.Ref) *ListRefsOutput {
	return &ListRefsOutput{Data: lo.Map(refs, func(ref sourcectl.Ref, _ int) *RefOutput {
		return &RefOutput{Name: ref.Name, Path: ref.Path, SHA: ref.SHA, LinkURL: ref.LinkURL}
	})}
}

// EmptyOutput 空响应
type EmptyOutput struct{}

// ListCodeRepositoriesInput 列出代码库请求
type ListCodeRepositoriesInput struct {
	// 别名或地址关键字，忽略大小写
	Keyword string `form:"keyword" binding:"omitempty,max=128"`
	// 页码，最小为 1
	Page int64 `form:"page" binding:"required,min=1"`
	// 每页数量
	PageSize int64 `form:"pageSize" binding:"required,oneof=5 10 20 50 100"`
}

// ToSpec 转为查询参数
func (in ListCodeRepositoriesInput) ToSpec(workspaceID string) coderepo.ListSpec {
	return coderepo.ListSpec{
		WorkspaceID: workspaceID,
		Keyword:     in.Keyword,
		Page:        in.Page,
		PageSize:    in.PageSize,
	}
}

// BkCIRegistrationOutput 代码库在蓝盾的登记信息
type BkCIRegistrationOutput struct {
	// 蓝盾代码库 Hash ID
	ID string `json:"id"`
	// 蓝盾代码库类型
	Type string `json:"type"`
}

// CodeRepositoryOutput 代码库
type CodeRepositoryOutput struct {
	Alias string `json:"alias"`
	URL   string `json:"url"`
	// Type 代码源名称
	Type string `json:"type"`
	// Kind 代码库类别
	Kind string `json:"kind" enums:"managed,bkci"`
	// HasCredential 是否配置了仓库账号密码
	HasCredential bool `json:"hasCredential"`
	// Username 仓库账号，密码不返回
	Username string `json:"username"`
	// BkCI 蓝盾登记信息，未登记时为 null
	BkCI      *BkCIRegistrationOutput `json:"bkci"`
	Creator   string                  `json:"creator"`
	CreatedAt time.Time               `json:"createdAt"`
	UpdatedAt time.Time               `json:"updatedAt"`
}

// ListCodeRepositoriesData 代码库列表
type ListCodeRepositoriesData struct {
	// Count 过滤后的总条数
	Count int64 `json:"count"`
	// Results 当前页的代码库
	Results []*CodeRepositoryOutput `json:"results"`
}

// ListCodeRepositoriesOutput 列出代码库响应
type ListCodeRepositoriesOutput struct {
	Data *ListCodeRepositoriesData `json:"data"`
}

// NewListCodeRepositoriesOutput 生成响应
func NewListCodeRepositoriesOutput(result *coderepo.ListResult) *ListCodeRepositoriesOutput {
	items := lo.Map(result.Items, func(item *coderepo.ListedRepository, _ int) *CodeRepositoryOutput {
		out := &CodeRepositoryOutput{
			Alias:         item.Alias,
			URL:           item.URL,
			Type:          item.Provider,
			Kind:          string(item.Kind),
			HasCredential: item.HasCredential,
			Username:      item.Username,
			Creator:       item.Creator,
			CreatedAt:     item.CreatedAt,
			UpdatedAt:     item.UpdatedAt,
		}
		if item.BkCIID != "" {
			out.BkCI = &BkCIRegistrationOutput{ID: item.BkCIID, Type: item.BkCIType}
		}
		return out
	})
	return &ListCodeRepositoriesOutput{
		Data: &ListCodeRepositoriesData{Count: int64(result.Total), Results: items},
	}
}

// SourceProviderOutput 代码源
type SourceProviderOutput struct {
	// 名称，即代码库配置的 type
	Name string `json:"name"`
	// 托管平台类型：bare_git 任意 Git 仓库（账号密码可选）/ bkci_git 蓝盾 OAuth 授权的 Git 仓库
	Spec string `json:"spec" enums:"bare_git,bkci_git"`
	// 展示名
	DisplayName string `json:"displayName"`
}

// ListSourceProvidersOutput 列出已启用的代码源响应
type ListSourceProvidersOutput struct {
	Data []*SourceProviderOutput `json:"data"`
}

// NewListSourceProvidersOutput 生成响应
func NewListSourceProvidersOutput(providers []sourcectl.Provider) *ListSourceProvidersOutput {
	return &ListSourceProvidersOutput{
		Data: lo.Map(providers, func(p sourcectl.Provider, _ int) *SourceProviderOutput {
			return &SourceProviderOutput{Name: p.Name, Spec: p.Spec, DisplayName: p.Label}
		}),
	}
}
