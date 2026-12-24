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

package gpa

import (
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	gpahandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/gpa"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewGetCmd returns a Command instance for 'app gpa get' sub command
func NewGetCmd() *cobra.Command {
	var appID, envName, outputFormat string

	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get the GPA config of an application in an environment",
		Long: `Get the GPA (autoscaler) config and its runtime status of an application in an environment.

The table view shows a flattened summary. Use -o json or -o yaml to see all fields,
including timeRanges remarks and status.statusMessage.

The runtime status is empty when GPA is disabled or the GPA resource is not yet present in the cluster.
When GPA is not configured, a hint is printed in table mode and null is printed for structured formats.`,
		Example: `  # Get the GPA config of an application in the prod environment
  bkms-cli app gpa get --app my-app --env prod

  # Output in JSON format
  bkms-cli app gpa get --app my-app --env prod -o json

  # Extract the current phase
  bkms-cli app gpa get --app my-app --env prod -o 'jq=.status.phase'`,
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			// 在解析应用前校验环境参数，包含显式传入空白字符串的情况。
			envName = strings.TrimSpace(envName)
			if envName == "" {
				return clierr.Usage(errors.New("--env must not be empty"))
			}
			return cmdutil.ResolveAppPreRunE(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := gpahandler.Get(cmd.Context(), client.New(), appID, envName)
			if err != nil {
				return errors.Wrap(err, "get gpa config")
			}

			readable := isReadableFormat(outputFormat)
			// 未配置：可读模式给出提示，结构化模式输出 null，保持机器可读。
			if cfg == nil && readable {
				console.Info("GPA is not configured for app %s in env %s", appID, envName)
				return nil
			}

			var data any = cfg
			if readable {
				data = gpahandler.ToTableRow(cfg)
				outputFormat = string(output.FormatTable)
			}
			formatted, err := output.FormatData(cmd.Context(), data, outputFormat)
			if err != nil {
				return errors.Wrap(err, "format output")
			}
			console.Info("%s", formatted)

			// 表格不展示 statusMessage，存在异常信息时单独提示
			if readable && cfg.Status != nil && cfg.Status.StatusMessage != "" {
				console.Warn("Status message: %s", cfg.Status.StatusMessage)
			}
			return nil
		},
	}

	cmdutil.AddAppFlags(cmd, &appID)
	cmd.Flags().StringVar(&envName, "env", "", "environment name (required)")
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")

	return cmd
}

// isReadableFormat 未指定格式或指定 table 时使用可读的表格展示。
func isReadableFormat(format string) bool {
	format = strings.TrimSpace(format)
	return format == "" || format == string(output.FormatTable)
}
