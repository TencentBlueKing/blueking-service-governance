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
	envhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/env"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewGetCmd returns a Command instance for 'env apm get' sub command.
func NewGetCmd() *cobra.Command {
	var workspaceID, envName, apmName, outputFormat string

	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get APM telemetry status",
		Long: `Get an APM instance and the enabled status of its metric, log, trace and profiling
data reporting, either by the environment bound to the APM (--env) or by APM name (--name).

Exactly one of --env or --name must be specified.`,
		Example: `  # Show APM telemetry status bound to an environment
  bkms-cli env apm get --workspace ws1 --env staging

  # Show APM telemetry status by APM name
  bkms-cli env apm get --workspace ws1 --name staging

  # Output in JSON format
  bkms-cli env apm get --workspace ws1 --env staging -o json`,
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)

			cli := client.New()
			var (
				env       *client.Env
				telemetry *client.EnvApmTelemetry
				err       error
			)
			if apmName != "" {
				telemetry, err = envhandler.GetApmTelemetryByName(cmd.Context(), cli, workspaceID, apmName)
			} else {
				env, telemetry, err = envhandler.GetEnvApmTelemetry(cmd.Context(), cli, workspaceID, envName)
			}
			if err != nil {
				return err
			}

			if outputFormat != "" {
				formatted, fmtErr := output.FormatData(cmd.Context(), telemetry, outputFormat)
				if fmtErr != nil {
					return errors.Wrap(fmtErr, "format output")
				}
				console.Info("%s", formatted)
				return nil
			}

			printEnvApmTelemetry(env, telemetry)
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&envName, "env", "", "environment name (mutually exclusive with --name)")
	cmd.Flags().StringVar(&apmName, "name", "", "APM name (mutually exclusive with --env)")
	output.AddFormatFlag(cmd, &outputFormat)

	cmd.MarkFlagsOneRequired("env", "name")
	cmd.MarkFlagsMutuallyExclusive("env", "name")
	return cmd
}

func printEnvApmTelemetry(env *client.Env, telemetry *client.EnvApmTelemetry) {
	if env != nil {
		console.Info("  %-20s %s", "Environment:", env.Name)
	}
	console.Info("  %-20s %s", "APM:", telemetry.ApmName)
	console.Info("  %-20s %s", "Metric:", enabledLabel(telemetry.MetricEnabled))
	console.Info("  %-20s %s", "Log:", enabledLabel(telemetry.LogEnabled))
	console.Info("  %-20s %s", "Trace:", enabledLabel(telemetry.TraceEnabled))
	console.Info("  %-20s %s", "Profiling:", enabledLabel(telemetry.ProfilingEnabled))
	if len(telemetry.AssociatedEnvs) > 0 {
		names := make([]string, 0, len(telemetry.AssociatedEnvs))
		for _, item := range telemetry.AssociatedEnvs {
			names = append(names, item.EnvName)
		}
		console.Info("  %-20s %s", "Associated Envs:", strings.Join(names, ", "))
	}
}

func enabledLabel(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}
