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
	"context"
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	envhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/env"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// telemetrySwitchOptions 描述一次数据上报开关变更的输入。
type telemetrySwitchOptions struct {
	workspaceID   string
	envName       string
	apmName       string
	telemetryType string
	enabled       bool
	action        string
}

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
			return runTelemetrySwitch(cmd.Context(), telemetrySwitchOptions{
				workspaceID:   workspaceID,
				envName:       envName,
				apmName:       apmName,
				telemetryType: telemetryType,
				enabled:       enabled,
				action:        action,
			})
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&envName, "env", "", "environment name (mutually exclusive with --name)")
	cmd.Flags().StringVar(&apmName, "name", "", "APM name (mutually exclusive with --env)")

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

// runTelemetrySwitch 解析目标 APM 并执行数据上报开关变更。
func runTelemetrySwitch(ctx context.Context, opts telemetrySwitchOptions) error {
	cli := client.New()
	byName := opts.apmName != ""
	env, telemetry, err := resolveTelemetryTarget(ctx, cli, opts.workspaceID, opts.envName, opts.apmName)
	if err != nil {
		return err
	}

	current := envhandler.IsApmTelemetryEnabled(telemetry, opts.telemetryType)
	if current == opts.enabled {
		printTelemetryAlreadyInState(telemetry, opts.telemetryType, opts.enabled, env, byName)
		return nil
	}

	result, err := envhandler.UpdateEnvApmTelemetry(
		ctx, cli, env.ID, opts.telemetryType, opts.enabled,
	)
	if err != nil {
		return err
	}
	if !result.Changed {
		printTelemetryAlreadyInState(telemetry, opts.telemetryType, opts.enabled, env, byName)
		return nil
	}

	printTelemetrySwitchSuccess(opts, env, telemetry, byName)
	return nil
}

// resolveTelemetryTarget 按环境名称或 APM 名称解析目标环境与 APM 上报状态。
func resolveTelemetryTarget(
	ctx context.Context,
	cli client.Client,
	workspaceID, envName, apmName string,
) (*client.Env, *client.EnvApmTelemetry, error) {
	if apmName == "" {
		return envhandler.GetEnvApmTelemetry(ctx, cli, workspaceID, envName)
	}

	telemetry, err := envhandler.GetApmTelemetryByName(ctx, cli, workspaceID, apmName)
	if err != nil {
		return nil, nil, err
	}
	if len(telemetry.AssociatedEnvs) == 0 || telemetry.AssociatedEnvs[0].EnvID == "" {
		return nil, nil, errors.Errorf("APM %q is not bound to any environment", apmName)
	}
	// 上报开关属于 APM，任取一个关联环境即可定位到该 APM 进行变更
	first := telemetry.AssociatedEnvs[0]
	return &client.Env{ID: first.EnvID, Name: first.EnvName}, telemetry, nil
}

// printTelemetrySwitchSuccess 输出变更成功提示。
func printTelemetrySwitchSuccess(
	opts telemetrySwitchOptions,
	env *client.Env,
	telemetry *client.EnvApmTelemetry,
	byName bool,
) {
	action := strings.ToUpper(opts.action[:1]) + opts.action[1:]
	if byName {
		console.Info(
			"✓ %s %s data reporting for APM %s",
			action,
			opts.telemetryType,
			telemetry.ApmName,
		)
	} else {
		console.Info(
			"✓ %s %s data reporting for environment %s (APM: %s)",
			action,
			opts.telemetryType,
			env.Name,
			telemetry.ApmName,
		)
	}
	console.Tips("Note: Redeploy running services for the new reporting status to take effect.")
}
