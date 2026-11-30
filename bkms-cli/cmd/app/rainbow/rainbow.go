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

// Package rainbow provides rainbow tconf command group
package rainbow

import "github.com/spf13/cobra"

// NewCmd returns a Command instance for 'app rainbow' command group
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rainbow",
		Short: "Manage the rainbow tconf entry for applications",
		Long: `Manage the rainbow tconf entry (page URL) for applications.

The rainbow tconf entry is the page URL embedded in the app's "业务配置" page.
Use this command to view, set or disable the rainbow tconf entry.`,
		DisableFlagsInUseLine: true,
	}

	// 查看应用七彩石入口
	cmd.AddCommand(NewViewCmd())
	// 设置应用七彩石入口
	cmd.AddCommand(NewSetCmd())
	// 关闭（删除）应用七彩石入口
	cmd.AddCommand(NewDisableCmd())

	return cmd
}
