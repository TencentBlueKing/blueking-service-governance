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
	"fmt"
	"os"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	deployhandler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/deploy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
)

// NewContinueCmd returns a Command instance for 'app deploy release continue' sub command
func NewContinueCmd() *cobra.Command {
	return newActionCmd(
		"continue",
		"Continue a paused batch release",
		`Continue the latest batch release after a pause.

Sends action "continue" once and returns immediately. Use
'app deploy release status' to check progress afterwards.`,
		false,
	)
}

// NewPauseCmd returns a Command instance for 'app deploy release pause' sub command
func NewPauseCmd() *cobra.Command {
	return newActionCmd(
		"pause",
		"Pause a batch release before the next batch",
		`Pause the latest batch release before the next batch.

Sends action "pause" once and returns immediately. Instances already updating in
the current batch continue to their target. Use 'app deploy release status' to
check progress afterwards.`,
		false,
	)
}

// NewBackwardCmd returns a Command instance for 'app deploy release backward' sub command
func NewBackwardCmd() *cobra.Command {
	return newActionCmd(
		"backward",
		"Return to the previous batch",
		`Return the latest batch release to the previous batch.

Sends action "backward" once. Instances updated by the current batch are restored
to the old image and the previous batch's pause policy is re-executed. Prompts for
confirmation unless --yes is given.`,
		true,
	)
}

// NewSkipCmd returns a Command instance for 'app deploy release skip' sub command
func NewSkipCmd() *cobra.Command {
	return newActionCmd(
		"skip",
		"Skip all remaining batches",
		`Skip all remaining batches of the latest batch release.

Sends action "skip" once: every remaining instance is updated to the new version
without further pauses. Prompts for confirmation unless --yes is given.`,
		true,
	)
}

// NewRollbackCmd returns a Command instance for 'app deploy release rollback' sub command
func NewRollbackCmd() *cobra.Command {
	return newActionCmd(
		"rollback",
		"Roll back the latest batch release",
		`Roll back the latest batch release and restore old pods.

Sends action "rollback" once. Running instances are restored to the old image; the
workload spec and image stay on the new version, so a later deploy starts from the
new image. Prompts for confirmation unless --yes is given.`,
		true,
	)
}

// newActionCmd 构造分批发布操作命令。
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
				if !isTerminal(os.Stdin) {
					return clierr.Usagef(
						"action %q requires confirmation; re-run with --yes when stdin is not a terminal", action,
					)
				}
				confirmed, err := cmdutil.PromptConfirm(
					fmt.Sprintf(
						"Send %q to the latest batch release? Type 'yes' to confirm: ", action,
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

			if err := deployhandler.OperateBatchRelease(
				cmd.Context(), appID, envName, deployID, action,
			); err != nil {
				return errors.Wrap(err, "operate batch release")
			}

			console.Info("✓ %s accepted", action)
			console.Tips("Next: %s", nextStatusHint(appID, envName, deployID))
			return nil
		},
	}

	cmdutil.AddWorkspaceFlag(cmd, &workspaceID)
	cmd.Flags().StringVar(&appID, "app", "", "application ID or name")
	cmd.Flags().StringVar(&envName, "env", "", "environment name (exactly one)")
	cmd.Flags().StringVar(&deployID, "deploy-id", "", "assert that the latest release is this deploy record")
	if destructive {
		cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the interactive confirmation")
	}

	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("env")

	return cmd
}

// isTerminal 判断标准输入是否连接终端。
func isTerminal(file *os.File) bool {
	return term.IsTerminal(int(file.Fd()))
}

// nextStatusHint 构造操作成功后查询状态的提示命令。
func nextStatusHint(appID, envName, deployID string) string {
	command := fmt.Sprintf("bkms-cli app deploy release status --app %s --env %s", appID, envName)
	if deployID != "" {
		command += " --deploy-id " + deployID
	}
	return command
}
