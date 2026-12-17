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

// newTelemetryTypeCmd returns a Command instance for 'env apm <type>' command group.
func newTelemetryTypeCmd(telemetryType string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   telemetryType,
		Short: "Manage " + telemetryType + " data reporting",
		Long: `Enable or disable ` + telemetryType + ` data reporting for an APM instance.

Specify the target by environment name (--env) or APM name (--name); exactly one is required.
Changes take effect for running services only after they are redeployed.`,
		DisableFlagsInUseLine: true,
	}

	cmd.AddCommand(newTelemetrySwitchCmd(telemetryType, true))
	cmd.AddCommand(newTelemetrySwitchCmd(telemetryType, false))
	return cmd
}

func newTelemetrySwitchCmd(telemetryType string, enabled bool) *cobra.Command {
	var workspaceID, envName, apmName string
	var yes bool

	action := "disable"
	short := "Disable " + telemetryType + " data reporting"
	if enabled {
		action = "enable"
		short = "Enable " + telemetryType + " data reporting"
	}

	cmd := &cobra.Command{
		Use:   action,
		Short: short,
		Long: `Enable or disable ` + telemetryType + ` data reporting for an APM instance.

Specify the target by environment name (--env) or APM name (--name); exactly one is required.`,
		Example: `  # By environment name
  bkms-cli env apm ` + telemetryType + ` ` + action + ` --workspace ws1 --env staging

  # By APM name
  bkms-cli env apm ` + telemetryType + ` ` + action + ` --workspace ws1 --name staging`,
		PreRun: cmdutil.CommonPreRun,
		RunE: func(cmd *cobra.Command, _ []string) error {
			workspaceID = cmdutil.GetWorkspaceID(workspaceID)

			cli := client.New()
			byName := apmName != ""
			var (
				env       *client.Env
				telemetry *client.EnvApmTelemetry
				err       error
			)
			if byName {
				telemetry, err = envhandler.GetApmTelemetryByName(cmd.Context(), cli, workspaceID, apmName)
				if err != nil {
					return err
				}
				if len(telemetry.AssociatedEnvs) == 0 || telemetry.AssociatedEnvs[0].EnvID == "" {
					return errors.Errorf("APM %q is not bound to any environment", apmName)
				}
				// 上报开关属于 APM，任取一个关联环境即可定位到该 APM 进行变更
				first := telemetry.AssociatedEnvs[0]
				env = &client.Env{ID: first.EnvID, Name: first.EnvName}
			} else {
				env, telemetry, err = envhandler.GetEnvApmTelemetry(cmd.Context(), cli, workspaceID, envName)
				if err != nil {
					return err
				}
			}

			current := envhandler.IsApmTelemetryEnabled(telemetry, telemetryType)
			if current == enabled {
				printTelemetryAlreadyInState(telemetry, telemetryType, enabled, env, byName)
				return nil
			}

			printTelemetryChangeInfo(env, telemetry, telemetryType, current, enabled, byName)
			if telemetryType == envhandler.ApmTelemetryTypeProfiling && enabled {
				printProfilingRisk(telemetry, sharedEnvNames(telemetry, env.Name, byName))
			}
			if err = confirmTelemetryChange(env, apmName, telemetryType, enabled, yes); err != nil {
				return err
			}

			result, err := envhandler.UpdateEnvApmTelemetry(
				cmd.Context(), cli, env.ID, telemetryType, enabled,
			)
			if err != nil {
				return err
			}
			if !result.Changed {
				printTelemetryAlreadyInState(telemetry, telemetryType, enabled, env, byName)
				return nil
			}

			if byName {
				console.Info(
					"✓ %s %s data reporting for APM %s",
					strings.ToUpper(action[:1])+action[1:],
					telemetryType,
					telemetry.ApmName,
				)
			} else {
				console.Info(
					"✓ %s %s data reporting for environment %s (APM: %s)",
					strings.ToUpper(action[:1])+action[1:],
					telemetryType,
					env.Name,
					telemetry.ApmName,
				)
			}
			console.Tips("Note: Redeploy running services for the new reporting status to take effect.")
			if shared := sharedEnvNames(telemetry, env.Name, byName); len(shared) > 0 {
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
	cmd.Flags().StringVar(&envName, "env", "", "environment name (mutually exclusive with --name)")
	cmd.Flags().StringVar(&apmName, "name", "", "APM name (mutually exclusive with --env)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip confirmation prompt")

	cmd.MarkFlagsOneRequired("env", "name")
	cmd.MarkFlagsMutuallyExclusive("env", "name")
	return cmd
}

func printTelemetryAlreadyInState(
	telemetry *client.EnvApmTelemetry,
	telemetryType string,
	enabled bool,
	env *client.Env,
	byName bool,
) {
	if byName {
		console.Info(
			"✓ APM %s %s reporting is already %s",
			telemetry.ApmName,
			telemetryType,
			enabledLabel(enabled),
		)
		return
	}
	console.Info(
		"✓ APM %s %s reporting is already %s for environment %s",
		telemetry.ApmName,
		telemetryType,
		enabledLabel(enabled),
		env.Name,
	)
}

func confirmTelemetryChange(env *client.Env, apmName, telemetryType string, enabled, yes bool) error {
	byName := apmName != ""
	confirmName, noun := env.Name, "environment"
	if byName {
		confirmName, noun = apmName, "APM"
	}

	if telemetryType == envhandler.ApmTelemetryTypeProfiling && enabled {
		if yes {
			return nil
		}
		input, err := cmdutil.PromptInput("Type the " + noun + " name '" + confirmName + "' to confirm: ")
		if err != nil {
			return errors.Wrap(err, "read confirmation")
		}
		if input != confirmName {
			return errors.Wrap(clierr.ErrCancelled, "input does not match "+noun+" name")
		}
		return nil
	}

	state := "disable"
	if enabled {
		state = "enable"
	}
	target := "environment " + env.Name
	if byName {
		target = "APM " + apmName
	}
	confirmed, err := cmdutil.PromptConfirm(
		"Confirm "+state+" "+telemetryType+" data reporting for "+target+"? (yes/no): ",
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
	current, target, byName bool,
) {
	if byName {
		console.Info("  %-20s %s", "APM:", telemetry.ApmName)
	} else {
		console.Info("  %-20s %s", "Environment:", env.Name)
		console.Info("  %-20s %s", "APM:", telemetry.ApmName)
	}
	console.Info("  %-20s %s", "Telemetry:", telemetryType)
	console.Info("  %-20s %s -> %s", "Change:", enabledLabel(current), enabledLabel(target))
	if shared := sharedEnvNames(telemetry, env.Name, byName); len(shared) > 0 {
		console.Warn(
			"  %-20s %s (the change applies to all of them)",
			"Shared APM:",
			strings.Join(shared, ", "),
		)
	}
}

func printProfilingRisk(telemetry *client.EnvApmTelemetry, sharedEnvs []string) {
	console.Warn("WARNING: Enabling profiling has the following risks:")
	console.Warn("  - Resource usage: profiling continuously collects process data and consumes extra CPU and memory.")
	console.Warn(
		"  - Language risk: it has a noticeable impact on Python processes; Go and other languages can enable it as needed.",
	)
	console.Warn("  - Production environments: profiling is usually not enabled in production.")
	console.Warn("  - Effective after redeploy: running services only report with the new status after redeployment.")
	if len(sharedEnvs) > 0 {
		console.Warn(
			"  - Shared APM: APM %s is also used by environments %s; the change applies to all of them.",
			telemetry.ApmName,
			strings.Join(sharedEnvs, ", "),
		)
	}
}

// sharedEnvNames 返回需要提示的共享环境名称。按 APM 名称操作时，只要关联环境多于一个就提示全部环境。
func sharedEnvNames(telemetry *client.EnvApmTelemetry, currentEnvName string, byName bool) []string {
	if !byName {
		return envhandler.SharedApmEnvNames(telemetry, currentEnvName)
	}
	if len(telemetry.AssociatedEnvs) <= 1 {
		return nil
	}
	names := make([]string, 0, len(telemetry.AssociatedEnvs))
	for _, env := range telemetry.AssociatedEnvs {
		names = append(names, env.EnvName)
	}
	return names
}
