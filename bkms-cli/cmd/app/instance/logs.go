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

// Package instance provides instance logs command
package instance

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	handler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/instance"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewLogsCmd returns a Command instance for 'app instance logs' sub command.
func NewLogsCmd() *cobra.Command {
	var opts handler.LogsOptions
	var outputFormat string

	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Print application instance logs",
		Long: `Print logs of an application instance (Pod).

Without any flag, the last 50 lines are printed. Use --tail to adjust the
number of lines (1-2000), --previous to print logs of the last terminated
container, --follow to keep following new lines, and --download to download
full logs (capped at 100000 lines / 30MB by the server) to a local file.

Notes:
  - --follow without --tail starts from the last 50 lines;
  - --tail=0 (print only new lines) is not supported.`,
		Example: `  # Print the last 50 lines
  bkms-cli app instance logs --app myapp --env test --instance pod-1

  # Print the last 100 lines
  bkms-cli app instance logs --app myapp --env test --instance pod-1 --tail 100

  # Keep following new lines starting from the last 50 lines
  bkms-cli app instance logs --app myapp --env test --instance pod-1 --follow

  # Print logs of the last terminated container
  bkms-cli app instance logs --app myapp --env test --instance pod-1 --previous

  # Download full logs to a local file
  bkms-cli app instance logs --app myapp --env test --instance pod-1 --download

  # Download to a specific file
  bkms-cli app instance logs --app myapp --env test --instance pod-1 --download --output-file ./pod-1.log`,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.Validate(); err != nil {
				return clierr.Usage(err)
			}
			switch {
			case opts.Download:
				if outputFormat != "" {
					return clierr.Usagef("--download cannot be used together with -o/--output")
				}
				path, err := handler.DownloadLogs(cmd.Context(), client.New(), opts)
				if err != nil {
					return errors.Wrap(err, "download instance logs")
				}
				console.Info("logs saved to %s", path)
				return nil
			case opts.Follow:
				if outputFormat != "" {
					return clierr.Usagef("--follow cannot be used together with -o/--output")
				}
				return errors.Wrap(handler.FollowLogs(cmd.Context(), client.New(), opts), "follow instance logs")
			default:
				entries, err := handler.ListLogs(cmd.Context(), client.New(), opts)
				if err != nil {
					return errors.Wrap(err, "list instance logs")
				}
				if outputFormat != "" {
					formatted, err := output.FormatData(cmd.Context(), entries, outputFormat)
					if err != nil {
						return errors.Wrap(err, "format output")
					}
					console.Info("%s", formatted)
					return nil
				}
				handler.PrintLogEntries(entries)
				return nil
			}
		},
	}

	cmdutil.AddAppFlags(cmd, &opts.AppID)
	cmd.Flags().StringVar(&opts.EnvName, "env", "", "environment name (required)")
	cmd.Flags().StringVar(&opts.InstanceID, "instance", "", "target Pod instance ID (required)")
	cmd.Flags().Int64VarP(&opts.TailLines, "tail", "n", 0,
		"number of lines from the end (1-2000, default: 50)")
	cmd.Flags().BoolVarP(&opts.Follow, "follow", "f", false, "keep following new log lines")
	cmd.Flags().BoolVarP(&opts.Previous, "previous", "p", false, "print logs of the last terminated container")
	cmd.Flags().BoolVarP(&opts.Download, "download", "d", false, "download full logs to a local file")
	cmd.Flags().StringVar(&opts.OutputFile, "output-file", "",
		"download destination file (default: filename provided by server)")
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")
	_ = cmd.MarkFlagRequired("instance")

	return cmd
}
