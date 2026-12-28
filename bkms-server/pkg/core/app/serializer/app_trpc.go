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

// Package serializer 定义 tRPC 应用相关的 Gin input/output 序列化结构和转换方法。
package serializer

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

// TrpcSpecInput is the tRPC spec input.
// TODO(bkmsApp-compat): 仅用于旧 POST /apps（type=trpc）与 PUT /apps/:appID/trpc-spec；
// 移除旧路由兼容层时随本文件一并删除（同时清理 AppModelSpecInput、UpdateAppModelSpecInput；
// 注意先将本文件内的 variableInputsToModel 移至 app_bkmsapp.go 或 app.go）。
type TrpcSpecInput struct {
	// 编程语言
	Language string `json:"language" binding:"required,oneof=go cpp python"`
	// 配置文件名，创建应用时必填，写入 framework def，应用模型不保存。
	// todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
	FileName string `json:"fileName"`
	// 配置文件路径，创建应用时必填，写入 framework def 的挂载目录，应用模型不保存。
	// todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
	FilePath string `json:"filePath" binding:"omitempty,mount_dir"`
	// 配置文件内容
	FileContent string `json:"fileContent"`
}

// TrpcSpecOutputObj is the tRPC spec output.
// TODO(bkmsApp-compat): 仅用于 GET /apps/:appID 的 appModelSpec.trpcSpec 兼容回填；
// 待所有客户端（bkms-cli / bkms-ui）改读 framework、language 与框架配置 def 后，
// 随 FrameworkSpecView 与 AppModelSpecOutputObj.TrpcSpec 一并删除。
type TrpcSpecOutputObj struct {
	// 编程语言
	Language string `json:"language"`
	// 配置文件名。
	// todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
	FileName string `json:"fileName"`
	// 配置文件路径。
	// todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
	FilePath string `json:"filePath"`
	// 配置文件内容
	FileContent string `json:"fileContent"`
}

// ToTrpcLifecycleCreateParams 将旧 tRPC 创建入参翻译为 bkmsApp 的 lifecycle.CreateParams（软过渡）。
func (input *AppModelSpecInput) ToTrpcLifecycleCreateParams() *lifecycle.CreateParams {
	params := &lifecycle.CreateParams{
		Command:         input.Command,
		Args:            input.Args,
		ShCommand:       input.ShCommand,
		EnvVars:         variableInputsToModel(input.EnvVars),
		FrameworkConfig: map[string]any{},
	}
	if input.TrpcSpec != nil {
		fileName := input.TrpcSpec.FileName
		if fileName == "" {
			fileName = appcfg.DefaultAppConfigFileName
		}
		params.FrameworkFile = &lifecycle.FrameworkFileParams{
			Name:     fileName,
			MountDir: input.TrpcSpec.FilePath,
			Content:  input.TrpcSpec.FileContent,
		}
	}
	return params
}

// ToTrpcSpecCompatParams 将 AppModelSpecInput 转换为旧 trpc-spec 兼容更新参数。
//
// Deprecated: bkmsApp 迁移兼容，仅供旧 trpc-spec 接口使用。
func (input *AppModelSpecInput) ToTrpcSpecCompatParams() *lifecycle.SpecCompatParams {
	// 更新 Spec 时忽略 EnvVars 以兼容旧客户端，应用环境变量应通过独立 CRUD 接口修改。
	params := &lifecycle.SpecCompatParams{
		Framework: appruntime.FrameworkTRPC,
		Command:   input.Command,
		Args:      input.Args,
		ShCommand: input.ShCommand,
	}
	if input.TrpcSpec != nil {
		params.Language = input.TrpcSpec.Language
		params.FileName = input.TrpcSpec.FileName
		params.FilePath = input.TrpcSpec.FilePath
	}
	return params
}

// variableInputsToModel 将 VariableInput 切片转换为 appmodel.Variable 切片
func variableInputsToModel(vars []VariableInput) []appmodel.Variable {
	if len(vars) == 0 {
		return nil
	}
	result := make([]appmodel.Variable, 0, len(vars))
	for _, v := range vars {
		result = append(result, appmodel.Variable{
			Key:         v.Key,
			Value:       v.Value,
			Description: v.Description,
			IsSensitive: v.IsSensitive,
		})
	}
	return result
}
