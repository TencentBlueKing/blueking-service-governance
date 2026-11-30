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

// Package rainbow provides rainbow set command
package rainbow

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	rainbowhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rainbow"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// NewSetCmd returns a Command instance for 'app rainbow set' sub command
func NewSetCmd() *cobra.Command {
	var appID, rawURL string

	cmd := &cobra.Command{
		Use:   "set",
		Short: "Set the rainbow tconf entry for an application",
		Long: `Set the rainbow tconf entry (page URL) for the specified application.

The URL must be an https address without user info and no longer than 2048 characters.
The address is validated locally and no request is sent when it is invalid.

The URL often contains shell special characters such as '&' and '?', so wrap it in
single or double quotes to prevent the shell from splitting it into multiple commands.`,
		Example: `  # Set the rainbow tconf entry for an application
  bkms-cli app rainbow set --app my-app --url 'https://rainbow.example.com/app?group_id=123&group_name=abc'`,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			entry, err := rainbowhandler.Set(cmd.Context(), client.New(), appID, rawURL)
			if err != nil {
				if errors.Is(err, rainbowhandler.ErrInvalidURL) {
					return clierr.Usage(err)
				}
				return errors.Wrap(err, "set rainbow tconf")
			}

			console.Info("✓ Rainbow tconf configured successfully")
			console.Info("  URL: %s", entry.URL)
			return nil
		},
	}

	cmdutil.AddAppFlags(cmd, &appID)
	cmd.Flags().StringVar(&rawURL, "url", "", "rainbow tconf page URL (https only)")

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("url")

	return cmd
}
