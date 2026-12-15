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

package rollout

import (
	"bytes"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	rollouthandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rollout"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewStatusCmd returns a Command instance for 'app rollout status' sub command
func NewStatusCmd() *cobra.Command {
	var appID, envName, deployID, outputFormat, workspaceID string

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the latest rollout status",
		Long: `Show the latest deploy and rollout progress once.

Reads the latest rollout of exactly one application environment and prints
the strategy snapshot, batch states and updated/pending pods. This is a one-shot
query: it never watches or polls. When no rollout is in progress it prints
a message and exits 0.

If --deploy-id is set, the command refuses to print a different rollout.`,
		Example: `  # Show the latest rollout status
  bkms-cli app rollout status --app my-app --env prod

  # Output JSON for scripting
  bkms-cli app rollout status --app my-app --env prod -o json

  # Assert that the latest rollout is a specific deploy record
  bkms-cli app rollout status --app my-app --env prod --deploy-id deploy-123`,
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if err := validateSingleEnv(envName); err != nil {
				return err
			}
			return cmdutil.ResolveAppPreRunE(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := rollouthandler.GetStatus(cmd.Context(), appID, envName, deployID)
			if err != nil {
				return errors.Wrap(err, "get rollout status")
			}

			if status == nil {
				return printEmptyStatus(cmd, appID, envName, outputFormat)
			}

			if outputFormat == "" || outputFormat == string(output.FormatTable) {
				printRolloutStatus(status)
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
	cmd.Flags().StringVar(&deployID, "deploy-id", "", "assert that the latest rollout is this deploy record")
	output.AddFormatFlag(cmd, &outputFormat)

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")

	return cmd
}

// printEmptyStatus 输出无 rollout 的结果：可读模式给出提示，结构化模式输出 null。
func printEmptyStatus(cmd *cobra.Command, appID, envName, outputFormat string) error {
	if outputFormat == "" || outputFormat == string(output.FormatTable) {
		console.Info("no rollout in progress for app %s in env %s", appID, envName)
		return nil
	}

	formatted, err := output.FormatData(cmd.Context(), nil, outputFormat)
	if err != nil {
		return errors.Wrap(err, "format output")
	}
	console.Info("%s", formatted)
	return nil
}

// printRolloutStatus 以可读格式输出 rollout 状态。输出示例（手动暂停在第 2 批）：
//
//	App        my-app
//	Env        prod
//	Deploy     6b1cb48f1bb0657ff5b00400
//	Status     deploying / manual-paused at batch 2/4 (rollout Running)
//	Strategy   careful-rollout (4 batches)
//	Images     v1.2.3 -> v1.2.4
//	Updated    3/10
//	Paused     since 2026-12-15 10:30:00 (paused=true: no next batch; current batch may still be updating)
//	Next       bkms-cli app rollout continue --app my-app --env prod --deploy-id 6b1cb48f1bb0657ff5b00400
//
//	#  TARGET  PAUSE          STATE          CURRENT
//	1  1       permanent      completed
//	2  30%     permanent      manual-paused  *
//	3  60%     duration 600s  pending
//	4  100%    none           pending
//
//	Updated pods (3): my-app-0, my-app-1, my-app-2
//	Pending pods (7): my-app-3, my-app-4, my-app-5, my-app-6, my-app-7, my-app-8, my-app-9
//
// 实例列表拉取失败时，最后两行替换为 "Pods       unavailable (failed to list instances)"；
// 存在无法判断版本的实例时额外输出 "Unknown pods (N): ..."。
// 没有进行中的 rollout 时由 printEmptyStatus 输出 "no rollout in progress for app <app> in env <env>"。
func printRolloutStatus(status *rollouthandler.Status) {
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
	console.Info("%-10s %s (%d batches)", "Strategy", strategyName, status.BatchCount)
	console.Info("%-10s %s -> %s", "Images", status.OldImageTag, status.NewImageTag)
	console.Info("%-10s %d/%d", "Updated", status.UpdatedReplicas, status.Replicas)
	if status.PauseStartTime != nil {
		console.Info("%-10s since %s (%s)", "Paused", formatPauseTime(status.PauseStartTime), pauseNote(status))
	}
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
func formatStatusLine(status *rollouthandler.Status) string {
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
func pauseNote(status *rollouthandler.Status) string {
	if status.BatchPhase == "timed-paused" {
		return "timed pause; current batch may still be updating"
	}
	return "paused=true: no next batch; current batch may still be updating"
}

// formatPauseTime 格式化暂停开始时间。
func formatPauseTime(t *time.Time) string {
	return t.Local().Format("2006-01-02 15:04:05")
}

// nextStatusCommand 构造暂停后继续发布并查询状态的提示命令。
func nextStatusCommand(status *rollouthandler.Status) string {
	command := fmt.Sprintf(
		"bkms-cli app rollout continue --app %s --env %s", status.AppID, status.EnvName,
	)
	if status.DeployID != "" {
		command += " --deploy-id " + status.DeployID
	}
	return command
}

// formatBatchTable 输出批次表；TARGET 与 PAUSE 直接使用策略快照。
func formatBatchTable(batches []rollouthandler.BatchStatus) string {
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
func printPodList(label string, pods []rollouthandler.Pod) {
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
