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

// Package rainbow provides rainbow view command
package rainbow

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	rainbowhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rainbow"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewViewCmd returns a Command instance for 'app rainbow view' sub command
func NewViewCmd() *cobra.Command {
	var appID, outputFormat string

	cmd := &cobra.Command{
		Use:   "view",
		Short: "View the rainbow tconf entry for an application",
		Long: `View the rainbow tconf entry (page URL) for the specified application.

The url is empty when the application has not configured a rainbow tconf entry.`,
		Example: `  # View the rainbow tconf entry for an application
  bkms-cli app rainbow view --app my-app`,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			entry, err := rainbowhandler.View(cmd.Context(), client.New(), appID)
			if err != nil {
				return errors.Wrap(err, "view rainbow tconf")
			}
			if entry == nil {
				entry = &client.RainbowTConfOutput{}
			}

			// 未显式指定输出格式时，未配置状态用文本提示；
			// 显式 -o json/yaml/table/jq 时始终输出结构化结果，保持机器可读。
			if entry.URL == "" && outputFormat == "" {
				console.Info("Rainbow tconf is not configured for app %s", appID)
				return nil
			}

			formatted, err := output.FormatData(cmd.Context(), entry, outputFormat)
			if err != nil {
				return errors.Wrap(err, "format output")
			}
			console.Info("%s", formatted)
			return nil
		},
	}

	cmdutil.AddAppFlags(cmd, &appID)
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")

	return cmd
}
