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

// Package serializer 定义 TAF 应用相关的 Gin input/output 序列化结构和转换方法。
package serializer

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

// TafSpecInput is the TAF spec input.
// TODO(bkmsApp-compat): 仅用于旧 POST /apps（type=taf）与 PUT /apps/:appID/taf-spec；
// 移除旧路由兼容层时随本文件一并删除（同时清理 AppModelSpecInput、UpdateAppModelSpecInput）。
type TafSpecInput struct {
	// 配置文件名，创建应用时必填，写入 framework def，应用模型不保存。
	// todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
	FileName string `json:"fileName"`
	// 配置文件路径，创建应用时必填，写入 framework def 的挂载目录，应用模型不保存。
	// todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
	FilePath string `json:"filePath" binding:"omitempty,mount_dir"`
	// 配置文件内容
	FileContent string `json:"fileContent"`
}

// TafSpecOutputObj is the TAF spec output.
// TODO(bkmsApp-compat): 仅用于 GET /apps/:appID 的 appModelSpec.tafSpec 兼容回填；
// 待所有客户端（bkms-cli / bkms-ui，含 taf/app-config.vue 中的类型引用）清理后，
// 随 FrameworkSpecView 与 AppModelSpecOutputObj.TafSpec 一并删除。
type TafSpecOutputObj struct {
	// 配置文件名。
	// todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
	FileName string `json:"fileName"`
	// 配置文件路径。
	// todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
	FilePath string `json:"filePath"`
	// 配置文件内容
	FileContent string `json:"fileContent"`
}

// ToTafLifecycleCreateParams 将旧 TAF 创建入参翻译为 bkmsApp 的 lifecycle.CreateParams（软过渡）。
func (input *AppModelSpecInput) ToTafLifecycleCreateParams() *lifecycle.CreateParams {
	params := &lifecycle.CreateParams{
		Command:         input.Command,
		Args:            input.Args,
		ShCommand:       input.ShCommand,
		EnvVars:         variableInputsToModel(input.EnvVars),
		FrameworkConfig: map[string]any{},
	}
	if input.TafSpec != nil {
		fileName := input.TafSpec.FileName
		if fileName == "" {
			fileName = appcfg.DefaultAppConfigFileName
		}
		params.FrameworkFile = &lifecycle.FrameworkFileParams{
			Name:     fileName,
			MountDir: input.TafSpec.FilePath,
			Content:  input.TafSpec.FileContent,
		}
	}
	return params
}

// ToTafSpecCompatParams 将 AppModelSpecInput 转换为旧 taf-spec 兼容更新参数。
//
// Deprecated: bkmsApp 迁移兼容，仅供旧 taf-spec 接口使用。
func (input *AppModelSpecInput) ToTafSpecCompatParams() *lifecycle.SpecCompatParams {
	// 更新 Spec 时忽略 EnvVars 以兼容旧客户端，应用环境变量应通过独立 CRUD 接口修改。
	params := &lifecycle.SpecCompatParams{
		Framework: appruntime.FrameworkTAF,
		Command:   input.Command,
		Args:      input.Args,
		ShCommand: input.ShCommand,
	}
	if input.TafSpec != nil {
		params.FileName = input.TafSpec.FileName
		params.FilePath = input.TafSpec.FilePath
	}
	return params
}
