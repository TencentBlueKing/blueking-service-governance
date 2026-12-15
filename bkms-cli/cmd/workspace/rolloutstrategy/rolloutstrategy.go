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

// Package rolloutstrategy provides workspace rollout strategy query commands.
package rolloutstrategy

import "github.com/spf13/cobra"

// NewCmd returns a Command instance for 'workspace rollout-strategy' command group
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rollout-strategy",
		Short: "Query workspace rollout strategies",
		Long: `Query rollout strategies available in a workspace.

A rollout strategy defines the batches of a rollout (see 'app rollout'); set it in
the rollout block of 'app deploy update' by ID or name. Rollout strategies are
read-only from the CLI. Use 'workspace rollout-strategy list' to discover strategies
and 'workspace rollout-strategy get' to inspect one.`,
		DisableFlagsInUseLine: true,
	}

	cmd.AddCommand(NewListCmd())
	cmd.AddCommand(NewGetCmd())

	return cmd
}
