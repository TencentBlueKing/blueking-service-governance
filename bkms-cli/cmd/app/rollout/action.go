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
	"fmt"
	"os"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	rollouthandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/rollout"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// NewContinueCmd returns a Command instance for 'app rollout continue' sub command
func NewContinueCmd() *cobra.Command {
	return newActionCmd(
		client.RolloutActionContinue,
		"Continue a paused rollout",
		`Continue the latest rollout after a pause.

Sends action "continue" once and returns immediately. Use
'app rollout status' to check progress afterwards.`,
		false,
	)
}

// NewPauseCmd returns a Command instance for 'app rollout pause' sub command
func NewPauseCmd() *cobra.Command {
	return newActionCmd(
		client.RolloutActionPause,
		"Pause the rollout before the next batch",
		`Pause the latest rollout before the next batch.

Sends action "pause" once and returns immediately. Instances already updating in
the current batch continue to their target. Use 'app rollout status' to
check progress afterwards.`,
		false,
	)
}

// NewBackwardCmd returns a Command instance for 'app rollout backward' sub command
func NewBackwardCmd() *cobra.Command {
	return newActionCmd(
		client.RolloutActionBackward,
		"Return to the previous batch (the rollout continues)",
		`Return the latest rollout to the previous batch. The rollout stays in progress.

Sends action "backward" once. Instances updated by the current batch are restored
to the old image and the previous batch's pause policy is re-executed. The rollout
is NOT ended: it can still be continued, paused, skipped or rolled back afterwards.
Not allowed on the first batch. Compare with 'rollback', which ends the rollout.

Prompts for confirmation unless --yes is given.`,
		true,
	)
}

// NewSkipCmd returns a Command instance for 'app rollout skip' sub command
func NewSkipCmd() *cobra.Command {
	return newActionCmd(
		client.RolloutActionSkip,
		"Skip all remaining batches",
		`Skip all remaining batches of the latest rollout.

Sends action "skip" once: every remaining instance is updated to the new version
without further pauses. Prompts for confirmation unless --yes is given.`,
		true,
	)
}

// NewRollbackCmd returns a Command instance for 'app rollout rollback' sub command
func NewRollbackCmd() *cobra.Command {
	return newActionCmd(
		client.RolloutActionRollback,
		"Roll back and end the latest rollout",
		`Roll back the latest rollout completely. The rollout ends.

Sends action "rollback" once. All instances are restored to the old image and the
rollout is finished: continue, pause, backward, skip and rollback are no longer
accepted for it. Compare with 'backward', which only returns one batch and keeps
the rollout in progress.

The workload spec and image stay on the new version, so a later deploy starts from
the new image. A later rollout must use the same batches as this one, or update all
instances at once (deploy without a rollout block).

Prompts for confirmation unless --yes is given.`,
		true,
	)
}

// newActionCmd 构造 rollout 操作命令。
// deployID 是可选断言：提供时先读取一次最新进度并校验归属，不提供时直接提交。
func newActionCmd(action, short, long string, destructive bool) *cobra.Command {
	var appID, envName, deployID, workspaceID string
	var yes bool

	cmd := &cobra.Command{
		Use:   action,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if err := validateSingleEnv(envName); err != nil {
				return err
			}
			return cmdutil.ResolveAppPreRunE(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if destructive && !yes {
				if !term.IsTerminal(int(os.Stdin.Fd())) {
					return clierr.Usagef(
						"action %q requires confirmation; re-run with --yes when stdin is not a terminal", action,
					)
				}
				confirmed, err := cmdutil.PromptConfirm(
					fmt.Sprintf(
						"Send %q to the latest rollout? Type 'yes' to confirm: ", action,
					),
					false,
				)
				if err != nil {
					return errors.Wrap(err, "read confirmation")
				}
				if !confirmed {
					return clierr.ErrCancelled
				}
			}

			if err := rollouthandler.Operate(
				cmd.Context(), appID, envName, deployID, action,
			); err != nil {
				return errors.Wrap(err, "operate rollout")
			}

			console.Info("✓ %s accepted", action)
			console.Tips("Next: %s", nextStatusHint(appID, envName, deployID))
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&appID, "app", "", "application ID or name")
	cmd.Flags().StringVar(&envName, "env", "", "environment name (exactly one)")
	cmd.Flags().StringVar(&deployID, "deploy-id", "", "assert that the latest rollout is this deploy record")
	if destructive {
		cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the interactive confirmation")
	}

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")

	return cmd
}

// nextStatusHint 构造操作成功后查询状态的提示命令。
func nextStatusHint(appID, envName, deployID string) string {
	command := fmt.Sprintf("bkms-cli app rollout status --app %s --env %s", appID, envName)
	if deployID != "" {
		command += " --deploy-id " + deployID
	}
	return command
}
