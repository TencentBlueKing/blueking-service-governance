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

// Package rainbow provides rainbow unset command
package rainbow

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	rainbowhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rainbow"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// NewUnsetCmd returns a Command instance for 'app rainbow unset' sub command
func NewUnsetCmd() *cobra.Command {
	var appID string

	cmd := &cobra.Command{
		Use:   "unset",
		Short: "Unset the rainbow tconf entry for an application",
		Long: `Unset the rainbow tconf entry (page URL) for the specified application.

The application returns to the not-configured state after unsetting.
Unsetting an application that is already not configured also succeeds.`,
		Example: `  # Unset the rainbow tconf entry for an application
  bkms-cli app rainbow unset --app my-app`,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := rainbowhandler.Unset(cmd.Context(), client.New(), appID); err != nil {
				return errors.Wrap(err, "unset rainbow tconf")
			}

			console.Info("✓ Rainbow tconf unset successfully")
			return nil
		},
	}

	cmdutil.AddAppFlags(cmd, &appID)

	_ = cmd.MarkFlagRequired("app")

	return cmd
}
