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

package serializer

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
)

// AppURIInput contains the app path parameter.
type AppURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
}

// CreateCrossEnvDeployInput contains the request body for a cross-env deploy.
type CreateCrossEnvDeployInput struct {
	// 更新内容：full 镜像+配置 / config 仅配置（各环境沿用最新部署记录的镜像 Tag） / image 仅镜像（原地重启）
	UpdateContent crossenv.UpdateMode `json:"updateContent" binding:"required,oneof=full config image" enums:"full,config,image"`
	// 所有目标环境共用的镜像 Tag：updateContent 为 full / image 时必填，为 config 时忽略
	ImageTag string `json:"imageTag"`
	// 目标环境，至少 1 个，环境名称不能重复；结果按此顺序返回
	Targets []CrossEnvDeployTarget `json:"targets" binding:"required,min=1,dive"`
}

// CrossEnvDeployTarget contains one target env of a cross-env deploy.
type CrossEnvDeployTarget struct {
	// 环境名称
	EnvName string `json:"envName" binding:"required,uri_slug"`
	// 副本数量；不传时保持当前副本数，启用自动扩缩容的环境不传；updateContent 为 image 时忽略
	Replicas *int32 `json:"replicas" binding:"omitempty,gte=1"`
}

// CreateCrossEnvDeployOutput is the response body for a cross-env deploy.
type CreateCrossEnvDeployOutput struct {
	Data CrossEnvDeployOutputObj `json:"data"`
}

// CrossEnvDeployOutputObj contains the per-env results of a cross-env deploy.
type CrossEnvDeployOutputObj struct {
	// 下发成功的环境数
	SuccessCount int `json:"successCount"`
	// 失败的环境数
	FailedCount int `json:"failedCount"`
	// 各环境的结果，按请求中 targets 的顺序
	Results []*CrossEnvDeployEnvResult `json:"results"`
}

// FromResults builds the output from per-env results and counts successes and failures.
func (o *CrossEnvDeployOutputObj) FromResults(results []*CrossEnvDeployEnvResult) CrossEnvDeployOutputObj {
	*o = CrossEnvDeployOutputObj{Results: results}
	for _, result := range results {
		if result.Success {
			o.SuccessCount++
		} else {
			o.FailedCount++
		}
	}
	return *o
}

// CrossEnvDeployEnvResult contains the result of one target env.
type CrossEnvDeployEnvResult struct {
	// 环境名称
	EnvName string `json:"envName"`
	// 是否下发成功；部署终态由该环境的部署状态轮询展示
	Success bool `json:"success"`
	// 下发成功时的部署记录 ID
	DeployID string `json:"deployID"`
	// 实际下发的镜像 Tag；updateContent 为 config 时为该环境沿用的镜像 Tag
	ImageTag string `json:"imageTag"`
	// 失败原因，成功时为 null；与全局错误结构一致，无权限时 details[0] 带权限中心用户组信息
	Error *bkerrs.GinError `json:"error"`
}

// CheckCrossEnvDeployInput contains the request body for a cross-env deploy check.
type CheckCrossEnvDeployInput struct {
	// 更新内容，取值与跨环境部署一致
	UpdateContent crossenv.UpdateMode `json:"updateContent" binding:"required,oneof=full config image" enums:"full,config,image"`
	// 待检查的环境，至少 1 个，环境名称不能重复；结果按此顺序返回
	EnvNames []string `json:"envNames" binding:"required,min=1,dive,required,uri_slug"`
}

// CheckCrossEnvDeployOutput is the response body for a cross-env deploy check.
type CheckCrossEnvDeployOutput struct {
	Data CrossEnvDeployCheckOutputObj `json:"data"`
}

// CrossEnvDeployCheckOutputObj contains the per-env check results.
type CrossEnvDeployCheckOutputObj struct {
	// 各环境的检查结果，按请求中 envNames 的顺序
	Results []*CrossEnvDeployCheckEnvResult `json:"results"`
}

// CrossEnvDeployCheckEnvResult contains the check result of one env.
type CrossEnvDeployCheckEnvResult struct {
	// 环境名称
	EnvName string `json:"envName"`
	// 是否可以按该更新方式部署
	Deployable bool `json:"deployable"`
	// updateContent 为 config 且可部署时为该环境沿用的镜像 Tag，其余为空
	ImageTag string `json:"imageTag"`
	// 不可部署的原因，可部署时为 null；与跨环境部署结果的 error 结构、错误码一致
	Error *bkerrs.GinError `json:"error"`
}
