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

package apm

import (
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewListCmd returns a Command instance for 'env apm list' sub command.
func NewListCmd() *cobra.Command {
	var workspaceID, outputFormat string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List APM instances and environment bindings in a workspace",
		Long: `List APM instances in a workspace along with the environments bound to each APM.

If you have set a default workspace using 'workspace set', the --workspace flag
is optional. Otherwise, you must specify it explicitly.`,
		Example: `  # List APMs in the default workspace
  bkms-cli env apm list

  # List APMs in a specific workspace
  bkms-cli env apm list --workspace ws1

  # Output in JSON format
  bkms-cli env apm list --workspace ws1 -o json`,
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)

			apms, err := client.New().ListWorkspaceApms(cmd.Context(), workspaceID)
			if err != nil {
				return errors.Wrap(err, "list workspace apms")
			}

			// json/yaml/jq 保留服务端完整字段；table（默认）展示绑定关系核心列
			var data any = apms
			if isTableFormat(outputFormat) {
				data = toAPMListTableRows(apms)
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
	output.AddFormatFlag(cmd, &outputFormat)

	return cmd
}

type apmListTableRow struct {
	Name           string `json:"name" yaml:"name"`
	Type           string `json:"type" yaml:"type"`
	AssociatedEnvs string `json:"associatedEnvs" yaml:"associatedEnvs"`
}

func toAPMListTableRows(apms []client.WorkspaceApm) []apmListTableRow {
	rows := make([]apmListTableRow, 0, len(apms))
	for _, apm := range apms {
		envNames := make([]string, 0, len(apm.AssociatedEnvs))
		for _, env := range apm.AssociatedEnvs {
			envNames = append(envNames, env.EnvName)
		}
		rows = append(rows, apmListTableRow{
			Name:           apm.Name,
			Type:           apm.Type,
			AssociatedEnvs: strings.Join(envNames, ", "),
		})
	}
	return rows
}

func isTableFormat(format string) bool {
	return strings.TrimSpace(format) == "" || strings.TrimSpace(format) == string(output.FormatTable)
}
