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

// Package release provides commands to observe and control the latest batch release.
package release

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
)

// NewCmd returns a Command instance for 'app deploy release' command group
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release",
		Short: "Observe and control the latest batch release",
		Long: `Observe and control the latest batch (gray) release of an application environment.

A batch release is started by 'bkms-cli app deploy update' with updateMode: Full (image + config)
or updateMode: Config (config only) plus a batchRelease block:
  batchRelease:
    strategy: <strategy ID or name>
The server advances the release batch by batch; these commands either query the latest
status once or submit one manual action. They never watch or wait for completion.

Only one environment can be specified. --env-type and comma-separated --env values are
not supported.`,
		Example: `  # Show the latest batch release status
  bkms-cli app deploy release status --app my-app --env prod

  # Continue a paused release
  bkms-cli app deploy release continue --app my-app --env prod

  # Roll back with confirmation
  bkms-cli app deploy release rollback --app my-app --env prod`,
		DisableFlagsInUseLine: true,
	}

	cmd.AddCommand(NewStatusCmd())
	cmd.AddCommand(NewContinueCmd())
	cmd.AddCommand(NewPauseCmd())
	cmd.AddCommand(NewBackwardCmd())
	cmd.AddCommand(NewSkipCmd())
	cmd.AddCommand(NewRollbackCmd())

	return cmd
}

// validateSingleEnv 校验分批发布只指定一个环境，拒绝逗号分隔的 --env。
func validateSingleEnv(envName string) error {
	if strings.Contains(envName, ",") {
		return clierr.Usagef(
			"batch release supports exactly one environment: " +
				"--env must be a single environment name without commas",
		)
	}
	if strings.TrimSpace(envName) == "" {
		return clierr.Usagef("--env is required and must contain a single environment name")
	}
	return nil
}
