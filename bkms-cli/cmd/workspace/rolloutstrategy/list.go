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

package rolloutstrategy

import (
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// pauseModeNone 表示批次完成后不暂停。
const pauseModeNone = "none"

// strategyTableRow 是 rollout 策略表格输出的精简行，批次与暂停数量由策略批次推导。
type strategyTableRow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Builtin     bool   `json:"builtin"`
	Batches     int    `json:"batches"`
	Pauses      int    `json:"pauses"`
	Description string `json:"description"`
}

// NewListCmd returns a Command instance for 'workspace rollout-strategy list' sub command
func NewListCmd() *cobra.Command {
	var workspaceID, keyword, outputFormat string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List workspace rollout strategies",
		Long: `List rollout strategies available in a workspace.

Built-in strategies are listed first, followed by workspace strategies, in the
order returned by the server. Use --keyword to filter by strategy name
(case-insensitive).`,
		Example: `  # List rollout strategies (default workspace)
  bkms-cli workspace rollout-strategy list

  # Filter strategies by name
  bkms-cli workspace rollout-strategy list --keyword careful

  # Output in JSON format
  bkms-cli workspace rollout-strategy list -o json`,
		Args:   cobra.NoArgs,
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)

			strategies, err := client.New().ListRolloutStrategies(cmd.Context(), workspaceID)
			if err != nil {
				return errors.Wrapf(err, "list rollout strategies in workspace %s", workspaceID)
			}

			strategies = filterStrategiesByName(strategies, keyword)

			// table（默认）展示精简列；JSON/YAML/jq 保留服务端完整对象，便于查看批次明细。
			var data any = strategies
			if isTableFormat(outputFormat) {
				data = toStrategyTableRows(strategies)
			}

			formatted, err := output.FormatData(cmd.Context(), data, outputFormat)
			if err != nil {
				return errors.Wrap(err, "format output")
			}
			console.Info("%s", formatted)
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&keyword, "keyword", "", "filter strategies by name (case-insensitive)")
	output.AddFormatFlag(cmd, &outputFormat)

	return cmd
}

// isTableFormat 判断是否输出表格；缺省格式对列表同样落为表格。
func isTableFormat(format string) bool {
	format = strings.TrimSpace(format)
	return format == "" || format == string(output.FormatTable)
}

// filterStrategiesByName 按名称做大小写不敏感的包含匹配，保持服务端返回顺序。
func filterStrategiesByName(strategies []client.RolloutStrategy, keyword string) []client.RolloutStrategy {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return strategies
	}

	lowerKeyword := strings.ToLower(keyword)
	filtered := make([]client.RolloutStrategy, 0, len(strategies))
	for _, strategy := range strategies {
		if strings.Contains(strings.ToLower(strategy.Name), lowerKeyword) {
			filtered = append(filtered, strategy)
		}
	}
	return filtered
}

// toStrategyTableRows 将 rollout 策略转换为表格输出行。默认表格输出示例：
//
//	ID                         NAME                       BUILTIN   BATCHES   PAUSES   DESCRIPTION
//	000000000000000000000003   Three-batch gray release   true      3         2        1 → 50% → 100%
//	6b1cb48f1bb0657ff5b0035e   careful-rollout            false     4         3        manual pause per batch
//
// BATCHES 为批次数，PAUSES 为暂停方式不是 none 的批次数（含 permanent 与 duration）；
// 批次明细（target / pauseMode / pauseSeconds）需使用 -o json / -o yaml 查看。
func toStrategyTableRows(strategies []client.RolloutStrategy) []strategyTableRow {
	rows := make([]strategyTableRow, 0, len(strategies))
	for _, strategy := range strategies {
		row := strategyTableRow{
			ID:          strategy.ID,
			Name:        strategy.Name,
			Builtin:     strategy.IsBuiltin,
			Batches:     len(strategy.Batches),
			Description: strategy.Description,
		}
		for _, batch := range strategy.Batches {
			if batch.PauseMode != "" && batch.PauseMode != pauseModeNone {
				row.Pauses++
			}
		}
		rows = append(rows, row)
	}
	return rows
}
