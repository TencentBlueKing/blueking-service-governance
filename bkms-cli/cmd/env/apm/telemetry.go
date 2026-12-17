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
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// NewTelemetryCmd returns a Command instance for 'env apm telemetry' command group.
func NewTelemetryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "telemetry",
		Short: "Manage APM telemetry data reporting",
		Long: `Enable or disable metric, log, trace and profiling data reporting for an environment's APM.

Enabling profiling requires extra confirmation and shows resource usage and language risks.`,
		DisableFlagsInUseLine: true,
	}

	cmd.AddCommand(newTelemetrySwitchCmd(true))
	cmd.AddCommand(newTelemetrySwitchCmd(false))
	return cmd
}

func newTelemetrySwitchCmd(enabled bool) *cobra.Command {
	var workspaceID, envName, telemetryType string
	var yes bool

	action := "disable"
	short := "Disable APM telemetry data reporting for an environment"
	if enabled {
		action = "enable"
		short = "Enable APM telemetry data reporting for an environment"
	}

	cmd := &cobra.Command{
		Use:    action,
		Short:  short,
		Long:   `Manage APM telemetry data reporting for an environment.`,
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)
			if !envhandler.IsValidApmTelemetryType(telemetryType) {
				return clierr.Usagef(
					"invalid --type %q: must be one of metric, log, trace, profiling",
					telemetryType,
				)
			}

			cli := client.New()
			env, telemetry, err := envhandler.GetEnvApmTelemetry(cmd.Context(), cli, workspaceID, envName)
			if err != nil {
				return err
			}

			current := envhandler.IsApmTelemetryEnabled(telemetry, telemetryType)
			if current == enabled {
				console.Info(
					"✓ APM %s (%s) %s reporting is already %s for environment %s",
					telemetry.ApmName,
					telemetry.ApmID,
					telemetryType,
					enabledLabel(enabled),
					env.Name,
				)
				return nil
			}

			printTelemetryChangeInfo(env, telemetry, telemetryType, current, enabled)
			if telemetryType == envhandler.ApmTelemetryTypeProfiling && enabled {
				printProfilingRisk(telemetry, env.Name)
			}
			if err = confirmTelemetryChange(env, telemetryType, enabled, yes); err != nil {
				return err
			}

			result, err := envhandler.UpdateEnvApmTelemetry(
				cmd.Context(), cli, env.ID, telemetryType, enabled,
			)
			if err != nil {
				return err
			}
			if !result.Changed {
				console.Info(
					"✓ APM %s (%s) %s reporting is already %s for environment %s",
					telemetry.ApmName,
					telemetry.ApmID,
					telemetryType,
					enabledLabel(enabled),
					env.Name,
				)
				return nil
			}

			console.Info(
				"✓ %s %s data reporting for environment %s (APM: %s)",
				strings.ToUpper(action[:1])+action[1:],
				telemetryType,
				env.Name,
				telemetry.ApmName,
			)
			console.Tips("Note: Redeploy running services for the new reporting status to take effect.")
			if shared := envhandler.SharedApmEnvNames(telemetry, envName); len(shared) > 0 {
				console.Warn(
					"APM %s is shared by environments: %s; the change applies to all of them.",
					telemetry.ApmName,
					strings.Join(shared, ", "),
				)
			}
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&envName, "env", "", "environment name (required)")
	cmd.Flags().StringVar(&telemetryType, "type", "", "telemetry type: metric, log, trace, profiling (required)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation prompt")

	_ = cmd.MarkFlagRequired("env")
	_ = cmd.MarkFlagRequired("type")
	return cmd
}

func confirmTelemetryChange(env *client.Env, telemetryType string, enabled, yes bool) error {
	if telemetryType == envhandler.ApmTelemetryTypeProfiling && enabled {
		if yes {
			return nil
		}
		input, err := cmdutil.PromptInput("Type the environment name '" + env.Name + "' to confirm: ")
		if err != nil {
			return errors.Wrap(err, "read confirmation")
		}
		if input != env.Name {
			return errors.Wrap(clierr.ErrCancelled, "input does not match environment name")
		}
		return nil
	}

	state := "disable"
	if enabled {
		state = "enable"
	}
	confirmed, err := cmdutil.PromptConfirm(
		"Confirm "+state+" "+telemetryType+" data reporting for environment "+env.Name+"? (yes/no): ",
		yes,
	)
	if err != nil {
		return errors.Wrap(err, "read confirmation")
	}
	if !confirmed {
		return clierr.ErrCancelled
	}
	return nil
}

func printTelemetryChangeInfo(
	env *client.Env,
	telemetry *client.EnvApmTelemetry,
	telemetryType string,
	current, target bool,
) {
	console.Info("  %-20s %s (%s)", "Environment:", env.Name, env.ID)
	console.Info("  %-20s %s (%s)", "APM:", telemetry.ApmName, telemetry.ApmID)
	console.Info("  %-20s %s", "Telemetry:", telemetryType)
	console.Info("  %-20s %s -> %s", "Change:", enabledLabel(current), enabledLabel(target))
	if shared := envhandler.SharedApmEnvNames(telemetry, env.Name); len(shared) > 0 {
		console.Warn(
			"  %-20s %s (the change applies to all of them)",
			"Shared APM:",
			strings.Join(shared, ", "),
		)
	}
}

func printProfilingRisk(telemetry *client.EnvApmTelemetry, envName string) {
	console.Warn("WARNING: Enabling profiling has the following risks:")
	console.Warn("  - Resource usage: profiling continuously collects process data and consumes extra CPU and memory.")
	console.Warn(
		"  - Language risk: it has a noticeable impact on Python processes; Go and other languages can enable it as needed.",
	)
	console.Warn("  - Production environments: profiling is usually not enabled in production.")
	console.Warn("  - Effective after redeploy: running services only report with the new status after redeployment.")
	if shared := envhandler.SharedApmEnvNames(telemetry, envName); len(shared) > 0 {
		console.Warn(
			"  - Shared APM: APM %s is also used by environments %s; the change applies to all of them.",
			telemetry.ApmName,
			strings.Join(shared, ", "),
		)
	}
}
