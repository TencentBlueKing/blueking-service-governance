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

// Package instance provides instance events command
package instance

import (
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	handler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/instance"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewEventsCmd returns a Command instance for 'app instance events' sub command.
func NewEventsCmd() *cobra.Command {
	var opts handler.EventsOptions
	var outputFormat string

	cmd := &cobra.Command{
		Use:   "events",
		Short: "List application instance events",
		Long: `List Kubernetes events of application instances (Pods) in an environment.

This command queries events of the specified Pods. Use --instance multiple
times or comma-separated to query events of several Pods at once.`,
		Example: `  # Events of a single Pod
  bkms-cli app instance events --app myapp --env test --instance pod-1

  # Events of multiple Pods
  bkms-cli app instance events --app myapp --env test --instance pod-1 --instance pod-2
  bkms-cli app instance events --app myapp --env test --instance pod-1,pod-2

  # Only warning events
  bkms-cli app instance events --app myapp --env test --instance pod-1 --level Warning

  # Limit to the latest 50 events
  bkms-cli app instance events --app myapp --env test --instance pod-1 --limit 50`,
		PreRunE: cmdutil.ResolveAppPreRunE,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.Validate(); err != nil {
				return clierr.Usage(err)
			}
			events, err := handler.ListEvents(cmd.Context(), client.New(), opts.AppID, opts.EnvName, opts)
			if err != nil {
				return errors.Wrap(err, "list instance events")
			}

			var data any = events
			if outputFormat == "" {
				data = handler.BuildEventOutputs(events, time.Now())
			}
			formatted, err := output.FormatData(cmd.Context(), data, outputFormat)
			if err != nil {
				return errors.Wrap(err, "format output")
			}
			console.Info("%s", formatted)
			return nil
		},
	}

	cmdutil.AddAppFlags(cmd, &opts.AppID)
	cmd.Flags().StringVar(&opts.EnvName, "env", "", "environment name (required)")
	cmd.Flags().StringSliceVar(&opts.InstanceIDs, "instance", nil,
		"filter by Pod instance ID (required, repeatable/comma-separated)")
	cmd.Flags().StringVar(&opts.Level, "level", "", "filter by event level (Normal/Warning)")
	cmd.Flags().IntVar(&opts.Limit, "limit", 0, "max number of events (default: all)")
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")
	_ = cmd.MarkFlagRequired("instance")

	return cmd
}
