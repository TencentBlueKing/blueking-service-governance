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

// Package releasestrategy provides workspace release strategy query commands.
package releasestrategy

import "github.com/spf13/cobra"

// NewCmd returns a Command instance for 'workspace release-strategy' command group
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release-strategy",
		Short: "Query workspace release strategies",
		Long: `Query release strategies available in a workspace.

Release strategies are read-only from the CLI. Use 'workspace release-strategy list'
to discover strategies and 'workspace release-strategy get' to inspect one.`,
		DisableFlagsInUseLine: true,
	}

	cmd.AddCommand(NewListCmd())
	cmd.AddCommand(NewGetCmd())

	return cmd
}
