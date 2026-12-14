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

package release

import (
	"bytes"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	deployhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/deploy"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewStatusCmd returns a Command instance for 'app deploy release status' sub command
func NewStatusCmd() *cobra.Command {
	var appID, envName, deployID, outputFormat, workspaceID string

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the latest batch release status",
		Long: `Show the latest deploy and batch release progress once.

Reads the latest batch release of exactly one application environment and prints
the strategy snapshot, batch states, updated/pending pods and the actions the
server would accept right now. This is a one-shot query: it never watches or
polls. When no batch release is in progress it prints a message and exits 0.

If --deploy-id is set, the command refuses to print a different release.`,
		Example: `  # Show the latest batch release status
  bkms-cli app deploy release status --app my-app --env prod

  # Output JSON for scripting
  bkms-cli app deploy release status --app my-app --env prod -o json

  # Assert that the latest release is a specific deploy record
  bkms-cli app deploy release status --app my-app --env prod --deploy-id deploy-123`,
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if err := validateSingleEnv(envName); err != nil {
				return err
			}
			return cmdutil.ResolveAppPreRunE(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := deployhandler.GetBatchReleaseStatus(cmd.Context(), appID, envName, deployID)
			if err != nil {
				return errors.Wrap(err, "get batch release status")
			}

			if status == nil {
				return printEmptyStatus(cmd, appID, envName, outputFormat)
			}

			if outputFormat == "" || outputFormat == string(output.FormatTable) {
				printBatchReleaseStatus(status)
				return nil
			}

			formatted, formatErr := output.FormatData(cmd.Context(), status, outputFormat)
			if formatErr != nil {
				return errors.Wrap(formatErr, "format output")
			}
			console.Info("%s", formatted)
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&appID, "app", "", "application ID or name")
	cmd.Flags().StringVar(&envName, "env", "", "environment name (exactly one)")
	cmd.Flags().StringVar(&deployID, "deploy-id", "", "assert that the latest release is this deploy record")
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")

	return cmd
}

// printEmptyStatus 输出无分批发布的结果：人类可读模式给出提示，结构化模式输出 null。
func printEmptyStatus(cmd *cobra.Command, appID, envName, outputFormat string) error {
	if outputFormat == "" || outputFormat == string(output.FormatTable) {
		console.Info("no batch release in progress for app %s in env %s", appID, envName)
		return nil
	}

	formatted, err := output.FormatData(cmd.Context(), nil, outputFormat)
	if err != nil {
		return errors.Wrap(err, "format output")
	}
	console.Info("%s", formatted)
	return nil
}

// printBatchReleaseStatus 以人类可读格式输出分批发布状态。
func printBatchReleaseStatus(status *deployhandler.BatchReleaseStatus) {
	strategyName := status.StrategyName
	if strategyName == "" {
		strategyName = status.StrategyID
	}
	if strategyName == "" {
		strategyName = "-"
	}

	console.Info("%-10s %s", "App", status.AppID)
	console.Info("%-10s %s", "Env", status.EnvName)
	console.Info("%-10s %s", "Deploy", status.DeployID)
	console.Info("%-10s %s", "Status", formatStatusLine(status))
	console.Info(
		"%-10s %s (%s, %d batches)", "Strategy", strategyName, status.StrategyKind(), status.BatchCount,
	)
	console.Info("%-10s %s -> %s", "Images", status.OldImageTag, status.NewImageTag)
	console.Info("%-10s %d/%d", "Updated", status.UpdatedReplicas, status.Replicas)
	if status.PauseStartTime != nil {
		console.Info("%-10s since %s (%s)", "Paused", formatPauseTime(status.PauseStartTime), pauseNote(status))
	}
	console.Info("%-10s %s", "Actions", formatActions(status.Actions))
	if status.Paused() {
		console.Info("%-10s %s", "Next", nextStatusCommand(status))
	}

	console.Info("")
	console.Info("%s", formatBatchTable(status.Batches))
	console.Info("")
	if !status.PodsAvailable {
		console.Info("%-10s %s", "Pods", "unavailable (failed to list instances)")
		return
	}
	printPodList("Updated", status.Pods.Updated)
	printPodList("Pending", status.Pods.Pending)
	if len(status.Pods.Unknown) > 0 {
		printPodList("Unknown", status.Pods.Unknown)
	}
}

// formatStatusLine 组合部署状态、批次状态、当前批次与 Rollout phase。
func formatStatusLine(status *deployhandler.BatchReleaseStatus) string {
	line := status.Status
	if status.Status == "deploying" && status.BatchPhase != "" {
		line += " / " + status.BatchPhase
	}
	if status.CurrentBatchNumber != nil && status.BatchCount > 0 {
		line += fmt.Sprintf(" at batch %d/%d", *status.CurrentBatchNumber, status.BatchCount)
	}
	if status.RolloutPhase != "" {
		line += " (rollout " + status.RolloutPhase + ")"
	}
	return line
}

// pauseNote 说明暂停语义：pause=true 只是不再进入下一批，本批可能仍在更新。
func pauseNote(status *deployhandler.BatchReleaseStatus) string {
	if status.BatchPhase == "timed-paused" {
		return "timed pause; current batch may still be updating"
	}
	return "paused=true: no next batch; current batch may still be updating"
}

// formatPauseTime 格式化暂停开始时间。
func formatPauseTime(t *time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
}

// formatActions 格式化允许的操作列表。
func formatActions(actions []string) string {
	if len(actions) == 0 {
		return "none"
	}
	return strings.Join(actions, ", ")
}

// nextStatusCommand 构造暂停后继续发布并查询状态的提示命令。
func nextStatusCommand(status *deployhandler.BatchReleaseStatus) string {
	command := fmt.Sprintf(
		"bkms-cli app deploy release continue --app %s --env %s", status.AppID, status.EnvName,
	)
	if status.DeployID != "" {
		command += " --deploy-id " + status.DeployID
	}
	return command
}

// formatBatchTable 输出批次表；TARGET 与 PAUSE 直接使用策略快照。
func formatBatchTable(batches []deployhandler.BatchReleaseBatchStatus) string {
	var buffer bytes.Buffer
	writer := tabwriter.NewWriter(&buffer, 0, 0, 2, ' ', 0)

	_, _ = fmt.Fprintln(writer, "#\tTARGET\tPAUSE\tSTATE\tCURRENT")
	for _, batch := range batches {
		current := ""
		if batch.Current {
			current = "*"
		}
		_, _ = fmt.Fprintf(
			writer, "%d\t%s\t%s\t%s\t%s\n",
			batch.Index+1, batch.Target, formatPause(batch.PauseMode, batch.PauseSeconds),
			batch.State, current,
		)
	}
	_ = writer.Flush()

	return trimTrailingSpaces(strings.TrimRight(buffer.String(), "\n"))
}

// trimTrailingSpaces 去掉表格每行末尾用于对齐的空白。
func trimTrailingSpaces(value string) string {
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// formatPause 格式化批次的暂停方式。
func formatPause(pauseMode string, pauseSeconds int) string {
	if pauseMode == "" {
		return "none"
	}
	if pauseMode == "duration" && pauseSeconds > 0 {
		return fmt.Sprintf("duration %ds", pauseSeconds)
	}
	return pauseMode
}

// printPodList 输出一类 Pod 的名称列表。
func printPodList(label string, pods []deployhandler.BatchReleasePod) {
	names := make([]string, 0, len(pods))
	for _, pod := range pods {
		names = append(names, pod.Name)
	}

	joined := "-"
	if len(names) > 0 {
		joined = strings.Join(names, ", ")
	}
	console.Info("%s pods (%d): %s", label, len(pods), joined)
}
