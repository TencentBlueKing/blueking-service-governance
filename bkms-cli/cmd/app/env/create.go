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

package env

import (
	"fmt"
	"strings"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
	handler "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/handler/env"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/clierr"
	cmdutil "github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/cmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/console"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/utils/output"
)

// NewCreateCmd 创建 app env create 子命令，仅创建应用专属特性环境。
func NewCreateCmd() *cobra.Command {
	var appID, source, displayName, outputFormat string
	var cloneEnvVars bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a feature environment from a standard environment",
		Long: `Create a feature environment owned by an application from a standard environment.
The new environment inherits the cluster and type of the source. The server generates its name,
which later commands such as 'app deploy create --env' use.

Namespace: a new namespace is created by default. If the source environment is on a federation
or shared cluster, its namespace is reused instead and resources get a generated name prefix.

Environment variables: not cloned by default. --clone-envvars clones the variables scoped to the
source environment, including descriptions and sensitive flags. Workspace, environment-type and
built-in variables are not cloned; they still apply through their own scopes.`,
		Example: `  # Create a feature environment
  bkms-cli app env create --app my-app --source-env staging --display-name 'New feature'

  # Also clone environment-scoped variables, then check them in the new environment
  bkms-cli app env create --app my-app --source-env staging --display-name 'New feature' --clone-envvars -o json
  bkms-cli envvar list env --env <feature-env-name>`,
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			// 在解析应用前规范化并校验必填参数，包含显式传入空白字符串的情况。
			source = strings.TrimSpace(source)
			displayName = strings.TrimSpace(displayName)
			if source == "" {
				return clierr.Usage(errors.New("--source-env must not be empty"))
			}
			if displayName == "" {
				return clierr.Usage(errors.New("--display-name must not be empty"))
			}
			return cmdutil.ResolveAppPreRunE(cmd, args)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := handler.CreateFeatureEnv(cmd.Context(), client.New(), appID, source, displayName, cloneEnvVars)
			if err != nil {
				return err
			}
			if env.NsSharing != nil {
				// 提示写入 stderr，避免影响 -o json 等结构化输出。
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
					"Note: source environment %q is on a federation or shared cluster, "+
						"the feature environment reuses namespace %q with resource prefix %q\n",
					source, lo.FromPtr(env.Cluster).Namespace, env.NsSharing.ResPrefix)
			}
			formatted, err := output.FormatData(cmd.Context(), env, outputFormat)
			if err != nil {
				return errors.Wrapf(
					err,
					"feature environment %s (%s) created, but formatting output failed",
					env.Name,
					env.ID,
				)
			}
			console.Info("%s", formatted)
			return nil
		},
	}
	cmdutil.AddAppFlags(cmd, &appID)
	cmd.Flags().StringVar(&source, "source-env", "", "Source standard environment name or ID (required)")
	cmd.Flags().StringVar(&displayName, "display-name", "", "Feature environment display name (required)")
	cmd.Flags().BoolVar(
		&cloneEnvVars, "clone-envvars", false, "Clone environment-scoped variables from the source environment",
	)
	output.AddFormatFlag(cmd, &outputFormat)
	_ = cmd.MarkFlagRequired("app")
	_ = cmd.MarkFlagRequired("source-env")
	_ = cmd.MarkFlagRequired("display-name")
	return cmd
}
