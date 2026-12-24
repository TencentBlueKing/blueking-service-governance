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

// Package gpa 提供应用环境 GPA（自动扩缩容）配置管理命令。
package gpa

import "github.com/spf13/cobra"

// NewCmd 创建应用 GPA 命令组。
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gpa",
		Short: "Manage application GPA (autoscaler) configs",
		Long: `Manage the GPA (General Pod Autoscaler) config of an application in an environment.

Each application has at most one GPA config per environment.`,
	}
	// 查询应用在指定环境的 GPA 配置
	cmd.AddCommand(NewGetCmd())
	return cmd
}
