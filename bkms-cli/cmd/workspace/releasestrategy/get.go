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

package releasestrategy

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	handler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/releasestrategy"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewGetCmd returns a Command instance for 'workspace release-strategy get' sub command
func NewGetCmd() *cobra.Command {
	var workspaceID, outputFormat string

	cmd := &cobra.Command{
		Use:   "get <id|name>",
		Short: "Get a workspace release strategy",
		Long: `Get a release strategy by ID or exact name.

The output defaults to YAML of the full strategy object. Use -o json for JSON,
-o table for a table, or -o jq=<expr> to extract fields.`,
		Example: `  # Get a strategy by ID or name (default workspace)
  bkms-cli workspace release-strategy get 66f1c2a4e4b0a1b2c3d4e5f6
  bkms-cli workspace release-strategy get careful-rollout

  # Output in JSON format
  bkms-cli workspace release-strategy get careful-rollout -o json`,
		Args:   cobra.ExactArgs(1),
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, args []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)
			cli := client.New()

			resolved, err := handler.Resolve(cmd.Context(), cli, workspaceID, args[0])
			if err != nil {
				return errors.Wrapf(err, "resolve release strategy %q", args[0])
			}

			strategy, err := cli.GetReleaseStrategy(cmd.Context(), workspaceID, resolved.ID)
			if err != nil {
				return errors.Wrapf(err, "get release strategy %s", resolved.ID)
			}

			formatted, err := output.FormatData(cmd.Context(), strategy, outputFormat)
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
