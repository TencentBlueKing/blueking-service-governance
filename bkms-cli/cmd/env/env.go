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

// Package env provide env command
package env

import (
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/cmd/env/apm"
)

// NewCmd create env command
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "env",
		Short: "Manage envs",
		Long: `Manage BKMS envs within workspaces.

Use this command to list and manage envs in your BKMS workspaces.`,
		DisableFlagsInUseLine: true,
	}

	// 工作空间下的环境（env）列表
	cmd.AddCommand(NewListCmd())
	// 创建环境
	cmd.AddCommand(NewCreateCmd())
	// 查看环境详情
	cmd.AddCommand(NewGetCmd())
	// 更新环境基本信息
	cmd.AddCommand(NewUpdateCmd())
	// 删除环境
	cmd.AddCommand(NewDeleteCmd())
	// 环境 APM 数据上报管理
	cmd.AddCommand(apm.NewCmd())

	return cmd
}
